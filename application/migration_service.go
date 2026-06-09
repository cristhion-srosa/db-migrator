package application

import (
	"context"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"db-migrator/domain/entity"
	"db-migrator/domain/port"
	"db-migrator/domain/rule"
	"db-migrator/infrastructure/migration"
	"github.com/google/uuid"
)

const (
	pseudoFKValidationBatchSize      = 10000
	pseudoFKValidationProgressStride = 50000
	valueValidationProgressStride    = 50000
	fkValidationProgressStride       = 50000
	validationSampleLimit            = 5
)

var boundedStringTypePattern = regexp.MustCompile(`(?i)^(?:varchar|character varying|char|character|nvarchar|national varchar|national char)\s*\(\s*(\d+)\s*\)$`)

type MigrationService struct {
	origin  port.DatabasePort
	target  port.DatabasePort
	emitter port.EventEmitterPort
	engine  *migration.Engine
	tracker *migration.IDTracker
}

func NewMigrationService(
	origin port.DatabasePort,
	target port.DatabasePort,
	emitter port.EventEmitterPort,
) *MigrationService {
	tracker := migration.NewIDTracker()
	return &MigrationService{
		origin:  origin,
		target:  target,
		emitter: emitter,
		tracker: tracker,
		engine:  migration.NewEngine(origin, target, tracker, emitter),
	}
}

func (s *MigrationService) BuildPlan(
	ctx context.Context,
	mappings []entity.TableMapping,
	originSchema *entity.SchemaInfo,
	targetSchema *entity.SchemaInfo,
	draft entity.TargetSchemaDraft,
	triggers []entity.TriggerMigration,
) (entity.MigrationPlan, error) {
	plan, err := migration.BuildPlan(mappings, originSchema, draft)
	if err != nil {
		return entity.MigrationPlan{}, err
	}
	triggerReview, err := s.ReviewTriggers(ctx, triggers, mappings, originSchema, targetSchema, draft)
	if err != nil {
		return entity.MigrationPlan{}, err
	}
	plan.Triggers, err = executableTriggerMigrations(triggers, triggerReview)
	if err != nil {
		return entity.MigrationPlan{}, err
	}
	if err := s.validatePseudoFKAmbiguity(ctx, plan); err != nil {
		return entity.MigrationPlan{}, err
	}
	return plan, nil
}

func (s *MigrationService) Execute(
	ctx context.Context,
	plan entity.MigrationPlan,
	schemaPlan entity.SchemaChangePlan,
	originSchema, targetSchema *entity.SchemaInfo,
	config entity.MigrationConfig,
) error {
	s.tracker.Clear()

	if schemaPlan.Blocked {
		return fmt.Errorf("target schema plan contains blocking issues")
	}

	schemaApplied := false
	if len(schemaPlan.ForwardSQL) > 0 {
		s.validationLog("info", "", fmt.Sprintf("Applying %d target schema changes...", len(schemaPlan.Operations)))
		if err := s.target.ApplySchemaPlan(ctx, schemaPlan); err != nil {
			s.validationLog("error", "", fmt.Sprintf("Target schema apply failed: %v", err))
			if len(schemaPlan.RollbackSQL) > 0 {
				if rollbackErr := s.target.RollbackSchemaPlan(ctx, schemaPlan); rollbackErr != nil {
					return fmt.Errorf("apply target schema changes: %w (rollback failed: %v)", err, rollbackErr)
				}
			}
			return fmt.Errorf("apply target schema changes: %w", err)
		}
		schemaApplied = true

		refreshed, err := s.target.IntrospectSchema(ctx)
		if err != nil {
			return fmt.Errorf("refresh target schema after schema changes: %w", err)
		}
		targetSchema = refreshed
		s.validationLog("info", "", "Target schema changes applied successfully")
	}

	// Provide FK and PK definitions to the engine
	fks := make(map[string][]entity.FKInfo)
	originPKs := make(map[string][]string)
	for _, t := range originSchema.Tables {
		if len(t.ForeignKeys) > 0 {
			fks[t.Name] = t.ForeignKeys
		}
		if len(t.PrimaryKey) > 0 {
			originPKs[t.Name] = t.PrimaryKey
		}
	}
	s.engine.SetOriginFKs(fks)
	s.engine.SetOriginPKs(originPKs)

	targetPKs := make(map[string][]string)
	targetTables := make(map[string]entity.TableInfo)
	columnGeneration := make(map[string]string)
	if targetSchema != nil {
		for _, t := range targetSchema.Tables {
			targetTables[t.Name] = t
			if len(t.PrimaryKey) > 0 {
				targetPKs[t.Name] = t.PrimaryKey
			}
		}
	}
	for _, config := range schemaPlan.ColumnGeneration {
		columnGeneration[config.Table+"."+config.Column] = config.Strategy
	}
	s.engine.SetTargetPKs(targetPKs)
	s.engine.SetTargetTables(targetTables)
	s.engine.SetColumnGenerationStrategies(columnGeneration)
	s.engine.SetWrapInTransaction(config.WrapInTransaction)
	s.engine.SetBatchSizes(config.FetchBatchSize, config.InsertBatchSize)
	s.engine.SetPreserveOriginIDs(config.PreserveOriginIDs)

	err := s.engine.Execute(ctx, plan)
	if err == nil {
		if err := s.applyTriggers(ctx, plan.Triggers); err != nil {
			return err
		}
		return nil
	}

	if !schemaApplied || len(schemaPlan.RollbackSQL) == 0 {
		return err
	}

	s.validationLog("warn", "", fmt.Sprintf("Data migration failed, attempting schema rollback: %v", err))
	if rollbackErr := s.target.RollbackSchemaPlan(ctx, schemaPlan); rollbackErr != nil {
		s.validationLog("error", "", fmt.Sprintf("Schema rollback failed: %v", rollbackErr))
		return fmt.Errorf("%w; schema rollback failed: %v", err, rollbackErr)
	}
	s.validationLog("info", "", "Target schema rollback completed")
	return err
}

func executableTriggerMigrations(
	triggers []entity.TriggerMigration,
	review entity.TriggerReviewResult,
) ([]entity.TriggerMigration, error) {
	if len(triggers) == 0 {
		return nil, nil
	}

	reviewByID := make(map[string]entity.TriggerReview, len(review.Reviews))
	for _, item := range review.Reviews {
		reviewByID[item.TriggerID] = item
	}

	selected := make([]entity.TriggerMigration, 0, len(triggers))
	for _, trigger := range triggers {
		if !trigger.Keep {
			continue
		}

		reviewItem, ok := reviewByID[trigger.ID]
		if !ok {
			return nil, fmt.Errorf("trigger review is missing for %s on %s", trigger.Name, trigger.OriginTable)
		}
		if reviewItem.Blocking {
			return nil, fmt.Errorf("trigger %s on %s has blocking compatibility issues", trigger.Name, trigger.OriginTable)
		}

		sqlText := effectiveTriggerSQL(trigger)
		if strings.TrimSpace(sqlText) == "" {
			return nil, fmt.Errorf("trigger %s on %s has no SQL to execute", trigger.Name, trigger.OriginTable)
		}

		next := trigger
		next.SQL = sqlText
		next.TargetTable = reviewItem.TargetTable
		selected = append(selected, next)
	}

	sort.SliceStable(selected, func(i, j int) bool {
		left := selected[i]
		right := selected[j]
		if left.TargetTable != right.TargetTable {
			return left.TargetTable < right.TargetTable
		}
		if left.ActionOrder != nil && right.ActionOrder != nil && *left.ActionOrder != *right.ActionOrder {
			return *left.ActionOrder < *right.ActionOrder
		}
		return left.Name < right.Name
	})

	return selected, nil
}

func (s *MigrationService) applyTriggers(ctx context.Context, triggers []entity.TriggerMigration) error {
	if len(triggers) == 0 {
		return nil
	}

	sqlStatements := make([]string, 0, len(triggers))
	for _, trigger := range triggers {
		sqlText := effectiveTriggerSQL(trigger)
		if strings.TrimSpace(sqlText) == "" {
			return fmt.Errorf("trigger %s on %s has no SQL to execute", trigger.Name, trigger.OriginTable)
		}
		sqlStatements = append(sqlStatements, sqlText)
	}

	s.validationLog("info", "", fmt.Sprintf("Applying %d trigger definitions...", len(triggers)))
	if err := s.target.ApplySchemaPlan(ctx, entity.SchemaChangePlan{ForwardSQL: sqlStatements}); err != nil {
		return fmt.Errorf("apply trigger definitions: %w", err)
	}
	s.validationLog("info", "", "Trigger definitions applied successfully")
	return nil
}

func (s *MigrationService) ValidateData(
	ctx context.Context,
	mappings []entity.TableMapping,
	originSchema *entity.SchemaInfo,
	targetSchema *entity.SchemaInfo,
	draft entity.TargetSchemaDraft,
	options entity.ValidationOptions,
) (*entity.ValidationResult, error) {
	targetDraftSchema := NewSchemaService().DraftToSchemaInfo(draft)
	targetColumns := buildTargetColumnIndex(targetDraftSchema)
	targetUCs := buildTargetUCIndex(targetDraftSchema)
	draftTables := make(map[string]entity.TargetTableDraft, len(draft.Tables))
	for _, table := range draft.Tables {
		draftTables[table.Name] = table
	}
	reporter := newValidationProgressReporter(s.emitter)
	disabledSteps := disabledValidationSteps(options)
	var issues []entity.ValidationIssue
	var rowValidationState *sharedRowValidationState

	if disabledSteps[validationStepCompatibility] {
		s.validationStepLog("warn", validationStepCompatibility, "", "Skipped compatibility validation. This can hide obvious NULL, zero-date, empty-string, and type-mismatch failures.")
		reporter.skipStep(validationStepCompatibility, "Skipped by user")
	} else {
		reporter.startStep(validationStepCompatibility, int64(countMappedColumns(mappings)), "columns", "")
		compatibilityIssues, err := s.validateColumnCompatibility(ctx, mappings, targetColumns, draftTables, reporter)
		if err != nil {
			reporter.failStep(validationStepCompatibility, err.Error())
			return nil, err
		}
		issues = append(issues, compatibilityIssues...)
		reporter.completeStep(validationStepCompatibility, "")
	}

	mappedEnabled := !disabledSteps[validationStepMappedValues]
	realFKEnabled := !disabledSteps[validationStepRealForeignKeys]
	pseudoEnabled := !disabledSteps[validationStepPseudoForeignKs]
	if mappedEnabled || realFKEnabled || pseudoEnabled {
		state, err := s.prepareSharedRowValidationState(
			ctx,
			mappings,
			originSchema,
			targetSchema,
			draft,
			mappedEnabled,
			realFKEnabled,
			pseudoEnabled,
		)
		if err != nil {
			failureStep := validationStepMappedValues
			switch {
			case mappedEnabled:
				failureStep = validationStepMappedValues
			case realFKEnabled:
				failureStep = validationStepRealForeignKeys
			default:
				failureStep = validationStepPseudoForeignKs
			}
			reporter.failStep(failureStep, err.Error())
			return nil, err
		}
		rowValidationState = state
	}

	if !mappedEnabled {
		s.validationStepLog("warn", validationStepMappedValues, "", "Skipped mapped-value validation. Invalid transformed values can now fail only during migration.")
		reporter.skipStep(validationStepMappedValues, "Skipped by user")
	}

	if !realFKEnabled {
		s.validationStepLog("warn", validationStepRealForeignKeys, "", "Skipped real foreign-key validation. Missing origin references can surface later as broken relationships or failed inserts.")
		reporter.skipStep(validationStepRealForeignKeys, "Skipped by user")
	}

	if mappedEnabled || realFKEnabled {
		visibleSteps := make([]string, 0, 2)
		if mappedEnabled {
			visibleSteps = append(visibleSteps, validationStepMappedValues)
		}
		if realFKEnabled {
			visibleSteps = append(visibleSteps, validationStepRealForeignKeys)
		}
		err := s.executeSharedRowValidationScan(ctx, rowValidationState, reporter, visibleSteps)
		if err != nil {
			reporter.failStep(currentSharedRowValidationStep(rowValidationState, visibleSteps), err.Error())
			return nil, err
		}
		if mappedEnabled {
			issues = append(issues, rowValidationState.mappedIssues...)
			s.validationStepLog("info", validationStepMappedValues, "", "Mapped-value validation complete")
			reporter.completeStep(validationStepMappedValues, "")
		}
		if realFKEnabled {
			issues = append(issues, rowValidationState.realFKIssues...)
			s.validationStepLog("info", validationStepRealForeignKeys, "", "Real foreign-key validation complete")
			reporter.completeStep(validationStepRealForeignKeys, "")
		}
	}

	if disabledSteps[validationStepUniqueChecks] {
		s.validationStepLog("warn", validationStepUniqueChecks, "", "Skipped unique-constraint validation. Duplicate rows across merged targets may now fail only during migration.")
		reporter.skipStep(validationStepUniqueChecks, "Skipped by user")
	} else {
		ucIssues := s.validateUniqueConstraints(ctx, mappings, targetUCs, reporter)
		issues = append(issues, ucIssues...)
		reporter.completeStep(validationStepUniqueChecks, "")
	}

	if !pseudoEnabled {
		s.validationStepLog("warn", validationStepPseudoForeignKs, "", "Skipped pseudo foreign-key validation. Missing tuple rewrites can now slip through until migration runtime.")
		reporter.skipStep(validationStepPseudoForeignKs, "Skipped by user")
	} else {
		if rowValidationState == nil {
			state, err := s.prepareSharedRowValidationState(
				ctx,
				mappings,
				originSchema,
				targetSchema,
				draft,
				false,
				false,
				true,
			)
			if err != nil {
				reporter.failStep(validationStepPseudoForeignKs, err.Error())
				return nil, err
			}
			rowValidationState = state
		}
		if !rowValidationState.scanned {
			if err := s.executeSharedRowValidationScan(ctx, rowValidationState, reporter, []string{validationStepPseudoForeignKs}); err != nil {
				reporter.failStep(validationStepPseudoForeignKs, err.Error())
				return nil, err
			}
		} else {
			reporter.startStep(validationStepPseudoForeignKs, rowValidationState.totalRowsForStep(validationStepPseudoForeignKs), "rows", "")
		}
		issues = append(issues, rowValidationState.pseudoIssues...)
		reporter.completeStep(validationStepPseudoForeignKs, "")
	}

	if len(issues) == 0 {
		s.validationLog("info", "", "Validation complete: no issues found")
	} else {
		s.validationLog("info", "", fmt.Sprintf("Validation complete: %d issues found", len(issues)))
	}
	reporter.completeRun()

	return &entity.ValidationResult{Issues: issues}, nil
}

func (s *MigrationService) validateColumnCompatibility(
	ctx context.Context,
	mappings []entity.TableMapping,
	targetColumns map[string]entity.ColumnInfo,
	draftTables map[string]entity.TargetTableDraft,
	reporter *validationProgressReporter,
) ([]entity.ValidationIssue, error) {
	var issues []entity.ValidationIssue
	var processed int64
	total := int64(countMappedColumns(mappings))

	for _, m := range mappings {
		s.validationStepLog("info", validationStepCompatibility, m.OriginTable, fmt.Sprintf("Validating %s -> %s...", m.OriginTable, m.TargetTable))

		for _, cm := range m.ColumnMappings {
			if err := ctx.Err(); err != nil {
				return nil, err
			}

			tc, ok := targetColumns[m.TargetTable+"."+cm.TargetColumn]
			if ok {
				originCat := rule.NormalizeType(cm.OriginType)
				targetCat := rule.NormalizeType(cm.TargetType)

				if !tc.IsNullable && tc.DefaultValue == nil && !tc.IsPrimaryKey {
					count, err := s.origin.CountWhere(ctx, m.OriginTable, fmt.Sprintf("%s IS NULL", cm.OriginColumn))
					if err != nil {
						return nil, fmt.Errorf("validate %s.%s: %w", m.OriginTable, cm.OriginColumn, err)
					}
					if count > 0 {
						s.validationStepLog("warn", validationStepCompatibility, m.OriginTable, fmt.Sprintf("Found %d rows with NULL in %s (target NOT NULL)", count, cm.OriginColumn))
						issues = append(issues, newValidationIssue(
							m.OriginTable,
							m.TargetTable,
							[]string{cm.OriginColumn},
							[]string{cm.TargetColumn},
							"null_not_null",
							count,
							fmt.Sprintf("%d rows with NULL in %s.%s -> %s.%s (target column is NOT NULL)", count, m.OriginTable, cm.OriginColumn, m.TargetTable, cm.TargetColumn),
							allowedResolutionsForIssueType("null_not_null"),
						))
						if draftTable, ok := draftTables[m.TargetTable]; ok {
							if draftColumn, ok := findDraftColumnByName(draftTable, cm.TargetColumn); ok {
								enrichValidationIssue(&issues[len(issues)-1], nil, cm, draftColumn, nil, 0)
							}
						}
					}
				}

				if originCat == "date" {
					cond := fmt.Sprintf("%s = '0000-00-00' OR %s = '0000-00-00 00:00:00'", cm.OriginColumn, cm.OriginColumn)
					count, err := s.origin.CountWhere(ctx, m.OriginTable, cond)
					if err != nil {
						count = 0
					}
					if count > 0 {
						s.validationStepLog("warn", validationStepCompatibility, m.OriginTable, fmt.Sprintf("Found %d rows with zero date in %s", count, cm.OriginColumn))
						issues = append(issues, newValidationIssue(
							m.OriginTable,
							m.TargetTable,
							[]string{cm.OriginColumn},
							[]string{cm.TargetColumn},
							"zero_date",
							count,
							fmt.Sprintf("%d rows with a zero date in %s.%s -> %s.%s", count, m.OriginTable, cm.OriginColumn, m.TargetTable, cm.TargetColumn),
							allowedResolutionsForIssueType("zero_date"),
						))
						if draftTable, ok := draftTables[m.TargetTable]; ok {
							if draftColumn, ok := findDraftColumnByName(draftTable, cm.TargetColumn); ok {
								enrichValidationIssue(&issues[len(issues)-1], nil, cm, draftColumn, nil, 0)
							}
						}
					}
				}

				if isStringCategory(originCat) && isNumericCategory(targetCat) {
					count, err := s.origin.CountWhere(ctx, m.OriginTable, fmt.Sprintf("%s = ''", cm.OriginColumn))
					if err != nil {
						return nil, fmt.Errorf("validate %s.%s: %w", m.OriginTable, cm.OriginColumn, err)
					}
					if count > 0 {
						s.validationStepLog("warn", validationStepCompatibility, m.OriginTable, fmt.Sprintf("Found %d rows with empty string in %s (numeric target)", count, cm.OriginColumn))
						issues = append(issues, newValidationIssue(
							m.OriginTable,
							m.TargetTable,
							[]string{cm.OriginColumn},
							[]string{cm.TargetColumn},
							"empty_numeric",
							count,
							fmt.Sprintf("%d rows with an empty string in %s.%s -> %s.%s (numeric target column)", count, m.OriginTable, cm.OriginColumn, m.TargetTable, cm.TargetColumn),
							allowedResolutionsForIssueType("empty_numeric"),
						))
						if draftTable, ok := draftTables[m.TargetTable]; ok {
							if draftColumn, ok := findDraftColumnByName(draftTable, cm.TargetColumn); ok {
								enrichValidationIssue(&issues[len(issues)-1], nil, cm, draftColumn, nil, 0)
							}
						}
					}
				}

				if cm.HasMismatch && len(cm.TransformRules) == 0 && strings.TrimSpace(cm.TransformExpression) == "" {
					rowCount, err := s.origin.GetRowCount(ctx, m.OriginTable)
					if err != nil {
						rowCount = 0
					}
					if rowCount > 0 {
						s.validationStepLog("warn", validationStepCompatibility, m.OriginTable, fmt.Sprintf("Type mismatch on %s without transform rules (%d rows)", cm.OriginColumn, rowCount))
						issues = append(issues, newValidationIssue(
							m.OriginTable,
							m.TargetTable,
							[]string{cm.OriginColumn},
							[]string{cm.TargetColumn},
							"type_mismatch",
							rowCount,
							fmt.Sprintf("%d rows in %s.%s -> %s.%s have a type mismatch without transform rules", rowCount, m.OriginTable, cm.OriginColumn, m.TargetTable, cm.TargetColumn),
							allowedResolutionsForIssueType("type_mismatch"),
						))
						if draftTable, ok := draftTables[m.TargetTable]; ok {
							if draftColumn, ok := findDraftColumnByName(draftTable, cm.TargetColumn); ok {
								enrichValidationIssue(&issues[len(issues)-1], nil, cm, draftColumn, nil, 0)
							}
						}
					}
				}
			}

			processed++
			reporter.updateStep(validationStepCompatibility, processed, total, "columns", fmt.Sprintf("%s -> %s", m.OriginTable, m.TargetTable))
		}
	}

	return issues, nil
}

func (s *MigrationService) validateUniqueConstraints(
	ctx context.Context,
	mappings []entity.TableMapping,
	targetUCs map[string][]entity.UniqueConstraint,
	reporter *validationProgressReporter,
) []entity.ValidationIssue {
	var issues []entity.ValidationIssue
	totalComparisons := int64(countUniqueConstraintComparisons(mappings, targetUCs))
	reporter.startStep(validationStepUniqueChecks, totalComparisons, "comparisons", "")
	var processed int64

	// Group mappings by target table
	targetToMappings := make(map[string][]entity.TableMapping)
	for _, m := range mappings {
		targetToMappings[m.TargetTable] = append(targetToMappings[m.TargetTable], m)
	}

	// Check shared targets (multiple origins → same target)
	for targetTable, tMappings := range targetToMappings {
		if len(tMappings) < 2 {
			continue
		}

		ucs, ok := targetUCs[targetTable]
		if !ok {
			origins := make([]string, len(tMappings))
			for k, m := range tMappings {
				origins[k] = m.OriginTable
			}
			s.validationStepLog("info", validationStepUniqueChecks, targetTable,
				fmt.Sprintf("Shared target %s (origins: %s) has no unique constraints", targetTable, joinCols(origins)))
			continue
		}

		ucNames := make([]string, len(ucs))
		for k, uc := range ucs {
			ucNames[k] = fmt.Sprintf("%s(%s)", uc.ConstraintName, joinCols(uc.Columns))
		}
		s.validationStepLog("info", validationStepUniqueChecks, targetTable,
			fmt.Sprintf("Checking %d unique constraints on shared target %s: %s", len(ucs), targetTable, joinCols(ucNames)))

		// For each pair of origin tables mapping to this target
		for i := 0; i < len(tMappings); i++ {
			for j := i + 1; j < len(tMappings); j++ {
				m1 := tMappings[i]
				m2 := tMappings[j]

				for _, uc := range ucs {
					originCols1 := make([]string, 0, len(uc.Columns))
					originCols2 := make([]string, 0, len(uc.Columns))
					allResolved := true

					for _, targetCol := range uc.Columns {
						oc1 := resolveOriginColumn(m1, targetCol)
						oc2 := resolveOriginColumn(m2, targetCol)
						if oc1 == "" || oc2 == "" {
							s.validationStepLog("warn", validationStepUniqueChecks, targetTable,
								fmt.Sprintf("Cannot resolve target column %s for constraint %s: %s->%q, %s->%q",
									targetCol, uc.ConstraintName, m1.OriginTable, oc1, m2.OriginTable, oc2))
							allResolved = false
							break
						}
						originCols1 = append(originCols1, oc1)
						originCols2 = append(originCols2, oc2)
					}

					if !allResolved {
						processed++
						reporter.updateStep(validationStepUniqueChecks, processed, totalComparisons, "comparisons", targetTable)
						continue
					}

					count, err := s.origin.CountDuplicatesAcrossTables(
						ctx, m1.OriginTable, originCols1, m2.OriginTable, originCols2)
					if err != nil {
						s.validationStepLog("warn", validationStepUniqueChecks, targetTable,
							fmt.Sprintf("Failed to check duplicates for %s: %v", uc.ConstraintName, err))
						processed++
						reporter.updateStep(validationStepUniqueChecks, processed, totalComparisons, "comparisons", targetTable)
						continue
					}

					if count > 0 {
						originLabel := fmt.Sprintf("%s(%s) / %s(%s)",
							m1.OriginTable, joinCols(originCols1),
							m2.OriginTable, joinCols(originCols2))
						targetLabel := joinCols(uc.Columns)
						s.validationStepLog("warn", validationStepUniqueChecks, targetTable,
							fmt.Sprintf("Found %d duplicate values: %s (unique constraint %s)",
								count, originLabel, uc.ConstraintName))
						issues = append(issues, newValidationIssue(
							m1.OriginTable+" + "+m2.OriginTable,
							targetTable,
							[]string{joinCols(originCols1) + " / " + joinCols(originCols2)},
							uc.Columns,
							"unique_violation",
							count,
							fmt.Sprintf("%d duplicate values across %s -> %s (unique constraint %s)", count, originLabel, targetLabel, uc.ConstraintName),
							allowedResolutionsForIssueType("unique_violation"),
						))
					}
					processed++
					reporter.updateStep(validationStepUniqueChecks, processed, totalComparisons, "comparisons", targetTable)
				}
			}
		}
	}

	return issues
}

type mappedColumnValidationSpec struct {
	mapping       entity.ColumnMapping
	targetColumn  entity.TargetColumnDraft
	maxLength     int
	enumName      string
	enumLabels    map[string]bool
	validateUUID  bool
	validateRules bool
}

func (s *MigrationService) validateMappedValues(
	ctx context.Context,
	mappings []entity.TableMapping,
	originSchema *entity.SchemaInfo,
	draft entity.TargetSchemaDraft,
	reporter *validationProgressReporter,
) ([]entity.ValidationIssue, error) {
	draftTables := make(map[string]entity.TargetTableDraft, len(draft.Tables))
	for _, table := range draft.Tables {
		draftTables[table.Name] = table
	}
	enumLabels := buildDraftEnumLabelIndex(draft.Enums)
	originPKs := buildOriginPKIndex(originSchema)
	totalRows := countMappedValueValidationRows(mappings, originSchema, draft, enumLabels)
	reporter.startStep(validationStepMappedValues, totalRows, "rows", "")

	s.validationStepLog("info", validationStepMappedValues, "", "Starting mapped-value validation scans...")
	var issues []entity.ValidationIssue
	var stepProcessed int64
	for _, mapping := range mappings {
		targetTable, ok := draftTables[mapping.TargetTable]
		if !ok {
			continue
		}

		specs := buildMappedColumnValidationSpecs(mapping, targetTable, enumLabels)
		if len(specs) == 0 {
			continue
		}

		fetchColumns := validationFetchColumnsForMapping(mapping, originPKs[mapping.OriginTable], nil)
		counts := make(map[string]int64)
		samples := make(map[string][]string)
		pkColumns := originPKs[mapping.OriginTable]
		useKeysetPagination := len(pkColumns) > 0
		offset := 0
		var afterCursor []interface{}
		var scannedRows int64
		nextProgressLog := int64(valueValidationProgressStride)
		s.validationStepLog("info", validationStepMappedValues, mapping.OriginTable,
			fmt.Sprintf("Scanning %s -> %s for mapped-value validation across %d column(s)...", mapping.OriginTable, mapping.TargetTable, len(specs)))

		for {
			if err := ctx.Err(); err != nil {
				return nil, err
			}

			req := port.FetchRowsRequest{
				Columns: append([]string(nil), fetchColumns...),
				Limit:   pseudoFKValidationBatchSize,
			}
			if useKeysetPagination {
				req.OrderBy = append([]string(nil), pkColumns...)
				if len(afterCursor) > 0 {
					req.After = append([]interface{}(nil), afterCursor...)
				}
			} else {
				req.Offset = offset
			}

			rows, err := s.origin.FetchRows(ctx, mapping.OriginTable, req)
			if err != nil {
				return nil, fmt.Errorf("validate mapped values for %s -> %s: %w", mapping.OriginTable, mapping.TargetTable, err)
			}
			if len(rows) == 0 {
				break
			}

			for _, row := range rows {
				scannedRows++
				skipRow := false
				for _, spec := range specs {
					finalValue, ok, err := validatedMappedValue(row, spec.mapping)
					if err != nil {
						issueID := buildValidationIssueID("transform_invalid", mapping.OriginTable, mapping.TargetTable, []string{spec.mapping.OriginColumn}, []string{spec.mapping.TargetColumn})
						counts[issueID]++
						addValidationSample(samples, issueID, row[spec.mapping.OriginColumn])
						continue
					}
					if rule.IsSkipRow(finalValue) {
						skipRow = true
						break
					}
					if !ok || finalValue == nil {
						continue
					}

					if spec.validateUUID && !valueIsValidUUID(finalValue) {
						issueID := buildValidationIssueID("invalid_uuid", mapping.OriginTable, mapping.TargetTable, []string{spec.mapping.OriginColumn}, []string{spec.mapping.TargetColumn})
						counts[issueID]++
						addValidationSample(samples, issueID, row[spec.mapping.OriginColumn])
					}
					if len(spec.enumLabels) > 0 && !enumAllowsValue(spec.enumLabels, finalValue) {
						issueID := buildValidationIssueID("invalid_enum", mapping.OriginTable, mapping.TargetTable, []string{spec.mapping.OriginColumn}, []string{spec.mapping.TargetColumn})
						counts[issueID]++
						addValidationSample(samples, issueID, row[spec.mapping.OriginColumn])
					}
					if spec.maxLength > 0 && valueExceedsLength(finalValue, spec.maxLength) {
						issueID := buildValidationIssueID("value_too_long", mapping.OriginTable, mapping.TargetTable, []string{spec.mapping.OriginColumn}, []string{spec.mapping.TargetColumn})
						counts[issueID]++
						addValidationSample(samples, issueID, row[spec.mapping.OriginColumn])
					}
				}
				if skipRow {
					continue
				}
			}
			stepProcessed += int64(len(rows))
			reporter.updateStep(validationStepMappedValues, stepProcessed, totalRows, "rows", fmt.Sprintf("%s -> %s", mapping.OriginTable, mapping.TargetTable))
			for scannedRows >= nextProgressLog {
				s.validationStepLog("info", validationStepMappedValues, mapping.OriginTable,
					fmt.Sprintf("Validated %d rows for mapped values on %s -> %s", scannedRows, mapping.OriginTable, mapping.TargetTable))
				nextProgressLog += valueValidationProgressStride
			}

			if useKeysetPagination {
				afterCursor = cursorValuesFromFetchedRow(rows[len(rows)-1], pkColumns)
			} else {
				offset += pseudoFKValidationBatchSize
			}
		}
		s.validationStepLog("info", validationStepMappedValues, mapping.OriginTable,
			fmt.Sprintf("Finished mapped-value validation for %s -> %s (%d rows checked)", mapping.OriginTable, mapping.TargetTable, scannedRows))

		for _, spec := range specs {
			originColumns := []string{spec.mapping.OriginColumn}
			targetColumns := []string{spec.mapping.TargetColumn}

			transformIssueID := buildValidationIssueID("transform_invalid", mapping.OriginTable, mapping.TargetTable, originColumns, targetColumns)
			if count := counts[transformIssueID]; count > 0 {
				issue := newBlockingValidationIssue(
					mapping.OriginTable,
					mapping.TargetTable,
					originColumns,
					targetColumns,
					"transform_invalid",
					count,
					fmt.Sprintf("%d rows in %s.%s -> %s.%s still fail the configured transform rules or target-type conversion", count, mapping.OriginTable, spec.mapping.OriginColumn, mapping.TargetTable, spec.mapping.TargetColumn),
				)
				enrichValidationIssue(&issue, samples[transformIssueID], spec.mapping, spec.targetColumn, spec.enumLabels, spec.maxLength)
				issues = append(issues, issue)
			}

			uuidIssueID := buildValidationIssueID("invalid_uuid", mapping.OriginTable, mapping.TargetTable, originColumns, targetColumns)
			if count := counts[uuidIssueID]; count > 0 {
				issue := newBlockingValidationIssue(
					mapping.OriginTable,
					mapping.TargetTable,
					originColumns,
					targetColumns,
					"invalid_uuid",
					count,
					fmt.Sprintf("%d rows in %s.%s -> %s.%s produce values that are not valid UUIDs", count, mapping.OriginTable, spec.mapping.OriginColumn, mapping.TargetTable, spec.mapping.TargetColumn),
				)
				enrichValidationIssue(&issue, samples[uuidIssueID], spec.mapping, spec.targetColumn, spec.enumLabels, spec.maxLength)
				issues = append(issues, issue)
			}

			enumIssueID := buildValidationIssueID("invalid_enum", mapping.OriginTable, mapping.TargetTable, originColumns, targetColumns)
			if count := counts[enumIssueID]; count > 0 {
				issue := newBlockingValidationIssue(
					mapping.OriginTable,
					mapping.TargetTable,
					originColumns,
					targetColumns,
					"invalid_enum",
					count,
					fmt.Sprintf("%d rows in %s.%s -> %s.%s produce values not present in target enum %s", count, mapping.OriginTable, spec.mapping.OriginColumn, mapping.TargetTable, spec.mapping.TargetColumn, spec.enumName),
				)
				enrichValidationIssue(&issue, samples[enumIssueID], spec.mapping, spec.targetColumn, spec.enumLabels, spec.maxLength)
				issues = append(issues, issue)
			}

			lengthIssueID := buildValidationIssueID("value_too_long", mapping.OriginTable, mapping.TargetTable, originColumns, targetColumns)
			if count := counts[lengthIssueID]; count > 0 {
				issue := newBlockingValidationIssue(
					mapping.OriginTable,
					mapping.TargetTable,
					originColumns,
					targetColumns,
					"value_too_long",
					count,
					fmt.Sprintf("%d rows in %s.%s -> %s.%s exceed the target length limit of %d characters", count, mapping.OriginTable, spec.mapping.OriginColumn, mapping.TargetTable, spec.mapping.TargetColumn, spec.maxLength),
				)
				enrichValidationIssue(&issue, samples[lengthIssueID], spec.mapping, spec.targetColumn, spec.enumLabels, spec.maxLength)
				issues = append(issues, issue)
			}
		}
	}

	return issues, nil
}

type realFKValidationSpec struct {
	name                  string
	referencedOriginTable string
	localOriginColumns    []string
	targetColumns         []string
}

type sharedRowValidationState struct {
	mappings       []*sharedRowValidationMapping
	draftTables    map[string]entity.TargetTableDraft
	originPKs      map[string][]string
	liveTargetRefs map[string]string

	mappedEnabled bool
	realFKEnabled bool
	pseudoEnabled bool

	mappedTotalRows int64
	realFKTotalRows int64
	pseudoTotalRows int64

	scanned      bool
	mappedIssues []entity.ValidationIssue
	realFKIssues []entity.ValidationIssue
	pseudoIssues []entity.ValidationIssue
}

type sharedRowValidationMapping struct {
	mapping      entity.TableMapping
	pkColumns    []string
	fetchColumns []string
	mapped       *sharedMappedValidationState
	realFK       *sharedRealFKValidationState
	pseudo       *sharedPseudoValidationState
}

type sharedMappedValidationState struct {
	specs           []mappedColumnValidationSpec
	counts          map[string]int64
	samples         map[string][]string
	scannedRows     int64
	nextProgressLog int64
}

type sharedRealFKValidationState struct {
	specs           []realFKValidationSpec
	missingCounts   map[string]int64
	samples         map[string][]string
	scannedRows     int64
	nextProgressLog int64
}

type sharedPseudoValidationState struct {
	targetTable            entity.TargetTableDraft
	columnMappingsByTarget map[string]entity.ColumnMapping
	pseudos                []entity.CompiledPseudoFKPlan
	partialCounts          map[string]int64
	missingCounts          map[string]int64
	scannedRows            int64
	nextProgressLog        int64
}

func (s *MigrationService) prepareSharedRowValidationState(
	ctx context.Context,
	mappings []entity.TableMapping,
	originSchema *entity.SchemaInfo,
	targetSchema *entity.SchemaInfo,
	draft entity.TargetSchemaDraft,
	mappedEnabled bool,
	realFKEnabled bool,
	pseudoEnabled bool,
) (*sharedRowValidationState, error) {
	if !mappedEnabled && !realFKEnabled && !pseudoEnabled {
		return nil, nil
	}

	state := &sharedRowValidationState{
		draftTables:    make(map[string]entity.TargetTableDraft, len(draft.Tables)),
		originPKs:      buildOriginPKIndex(originSchema),
		liveTargetRefs: resolveLiveTargetTableNames(draft, targetSchema),
		mappedEnabled:  mappedEnabled,
		realFKEnabled:  realFKEnabled,
		pseudoEnabled:  pseudoEnabled && draftHasPseudoForeignKeys(draft),
	}
	for _, table := range draft.Tables {
		state.draftTables[table.Name] = table
	}

	mappingStatesByKey := make(map[string]*sharedRowValidationMapping, len(mappings))
	for _, mapping := range mappings {
		mappingState := &sharedRowValidationMapping{
			mapping:   mapping,
			pkColumns: append([]string(nil), state.originPKs[mapping.OriginTable]...),
		}
		mappingStatesByKey[validationMappingKey(mapping)] = mappingState
		state.mappings = append(state.mappings, mappingState)
	}

	if mappedEnabled {
		enumLabels := buildDraftEnumLabelIndex(draft.Enums)
		for _, mappingState := range state.mappings {
			targetTable, ok := state.draftTables[mappingState.mapping.TargetTable]
			if !ok {
				continue
			}
			specs := buildMappedColumnValidationSpecs(mappingState.mapping, targetTable, enumLabels)
			if len(specs) == 0 {
				continue
			}
			mappingState.mapped = &sharedMappedValidationState{
				specs:           specs,
				counts:          make(map[string]int64),
				samples:         make(map[string][]string),
				nextProgressLog: int64(valueValidationProgressStride),
			}
			state.mappedTotalRows += tableRowCount(originSchema, mappingState.mapping.OriginTable)
		}
	}

	if realFKEnabled {
		mappingsByOrigin := make(map[string]entity.TableMapping, len(mappings))
		for _, mapping := range mappings {
			mappingsByOrigin[mapping.OriginTable] = mapping
		}
		for _, mappingState := range state.mappings {
			originTable, ok := FindTable(originSchema, mappingState.mapping.OriginTable)
			if !ok || len(originTable.ForeignKeys) == 0 {
				continue
			}
			specs := buildRealFKValidationSpecs(mappingState.mapping, originTable.ForeignKeys, state.originPKs, mappingsByOrigin)
			if len(specs) == 0 {
				continue
			}
			mappingState.realFK = &sharedRealFKValidationState{
				specs:           specs,
				missingCounts:   make(map[string]int64),
				samples:         make(map[string][]string),
				nextProgressLog: int64(fkValidationProgressStride),
			}
			state.realFKTotalRows += tableRowCount(originSchema, mappingState.mapping.OriginTable)
		}
	}

	if state.pseudoEnabled {
		plan, err := migration.BuildPlan(mappings, originSchema, draft)
		if err != nil {
			return nil, err
		}
		if err := s.validatePseudoFKAmbiguity(ctx, plan); err != nil {
			return nil, err
		}

		for _, step := range plan.Steps {
			if len(step.PseudoForeignKeys) == 0 {
				continue
			}
			mappingState, ok := mappingStatesByKey[validationMappingKey(step.TableMapping)]
			if !ok {
				continue
			}
			columnMappingsByTarget := make(map[string]entity.ColumnMapping, len(step.TableMapping.ColumnMappings))
			for _, columnMapping := range step.TableMapping.ColumnMappings {
				columnMappingsByTarget[columnMapping.TargetColumn] = columnMapping
			}
			mappingState.pseudo = &sharedPseudoValidationState{
				targetTable:            state.draftTables[step.TableMapping.TargetTable],
				columnMappingsByTarget: columnMappingsByTarget,
				pseudos:                append([]entity.CompiledPseudoFKPlan(nil), step.PseudoForeignKeys...),
				partialCounts:          make(map[string]int64),
				missingCounts:          make(map[string]int64),
				nextProgressLog:        int64(pseudoFKValidationProgressStride),
			}
			state.pseudoTotalRows += tableRowCount(originSchema, step.TableMapping.OriginTable)
		}
	}

	activeMappings := make([]*sharedRowValidationMapping, 0, len(state.mappings))
	for _, mappingState := range state.mappings {
		if mappingState.mapped == nil && mappingState.realFK == nil && mappingState.pseudo == nil {
			continue
		}
		extraColumns := make([]string, 0)
		if mappingState.realFK != nil {
			extraColumns = append(extraColumns, realFKLocalColumns(mappingState.realFK.specs)...)
		}
		if mappingState.pseudo != nil {
			for _, pseudo := range mappingState.pseudo.pseudos {
				extraColumns = append(extraColumns, pseudo.LocalOriginColumns...)
			}
		}
		mappingState.fetchColumns = validationFetchColumnsForMapping(mappingState.mapping, mappingState.pkColumns, extraColumns)
		activeMappings = append(activeMappings, mappingState)
	}
	state.mappings = activeMappings

	return state, nil
}

func (s *MigrationService) executeSharedRowValidationScan(
	ctx context.Context,
	state *sharedRowValidationState,
	reporter *validationProgressReporter,
	visibleSteps []string,
) error {
	if state == nil || state.scanned {
		return nil
	}

	if state.mappedEnabled {
		s.validationStepLog("info", validationStepMappedValues, "", "Starting mapped-value validation scans...")
	}
	if state.realFKEnabled {
		s.validationStepLog("info", validationStepRealForeignKeys, "", "Starting real foreign-key validation scans...")
	}

	currentStepID := currentSharedRowValidationStep(state, visibleSteps)
	if len(visibleSteps) > 0 {
		updates := make([]validationStepUpdate, 0, len(visibleSteps))
		for _, stepID := range visibleSteps {
			updates = append(updates, validationStepUpdate{
				StepID: stepID,
				Status: "running",
				Total:  state.totalRowsForStep(stepID),
				Unit:   "rows",
			})
		}
		reporter.syncSteps(currentStepID, updates)
	}

	realFKReferencedCaches := make(map[string]map[string]bool)
	pseudoOriginTupleCaches := make(map[string]map[string]bool)
	pseudoTargetTupleCaches := make(map[string]map[string]bool)
	processedByStep := make(map[string]int64, len(visibleSteps))
	visibleSet := make(map[string]bool, len(visibleSteps))
	for _, stepID := range visibleSteps {
		visibleSet[stepID] = true
	}

	for _, mappingState := range state.mappings {
		if mappingState.realFK != nil {
			for _, spec := range mappingState.realFK.specs {
				if _, ok := realFKReferencedCaches[spec.referencedOriginTable]; ok {
					continue
				}
				s.validationStepLog("info", validationStepRealForeignKeys, mappingState.mapping.OriginTable,
					fmt.Sprintf("Loading referenced origin keys from %s for foreign-key validation...", spec.referencedOriginTable))
				cache, err := loadTupleTokenSet(ctx, s.origin, spec.referencedOriginTable, state.originPKs[spec.referencedOriginTable], pseudoFKValidationBatchSize)
				if err != nil {
					return fmt.Errorf("validate foreign key %s on %s -> %s: load referenced origin keys from %s: %w", spec.name, mappingState.mapping.OriginTable, mappingState.mapping.TargetTable, spec.referencedOriginTable, err)
				}
				realFKReferencedCaches[spec.referencedOriginTable] = cache
				s.validationStepLog("info", validationStepRealForeignKeys, mappingState.mapping.OriginTable,
					fmt.Sprintf("Loaded %d referenced origin keys from %s for foreign-key validation", len(cache), spec.referencedOriginTable))
			}
		}

		if mappingState.pseudo != nil {
			for _, pseudo := range mappingState.pseudo.pseudos {
				for _, lookup := range pseudo.OriginLookups() {
					if _, ok := pseudoOriginTupleCaches[lookup.OriginTable]; ok {
						continue
					}
					s.validationStepLog("info", validationStepPseudoForeignKs, mappingState.mapping.TargetTable,
						fmt.Sprintf("Loading pseudo foreign key reference keys from origin %s for %s...", lookup.OriginTable, pseudo.Name))
					cache, err := loadTupleTokenSet(ctx, s.origin, lookup.OriginTable, state.originPKs[lookup.OriginTable], pseudoFKValidationBatchSize)
					if err != nil {
						return fmt.Errorf("validate pseudo foreign key %s on %s: load origin keys from %s: %w", pseudo.Name, mappingState.mapping.TargetTable, lookup.OriginTable, err)
					}
					pseudoOriginTupleCaches[lookup.OriginTable] = cache
					s.validationStepLog("info", validationStepPseudoForeignKs, mappingState.mapping.TargetTable,
						fmt.Sprintf("Loaded %d pseudo foreign key reference keys from origin %s for %s", len(cache), lookup.OriginTable, pseudo.Name))
				}
				if _, ok := pseudoTargetTupleCaches[pseudo.ReferencedTargetTable]; ok {
					continue
				}
				liveTableName, ok := state.liveTargetRefs[pseudo.ReferencedTargetTable]
				if !ok {
					pseudoTargetTupleCaches[pseudo.ReferencedTargetTable] = map[string]bool{}
					s.validationStepLog("info", validationStepPseudoForeignKs, mappingState.mapping.TargetTable,
						fmt.Sprintf("Skipping live target fallback scan for pseudo foreign key %s because %s does not exist yet", pseudo.Name, pseudo.ReferencedTargetTable))
					continue
				}
				s.validationStepLog("info", validationStepPseudoForeignKs, mappingState.mapping.TargetTable,
					fmt.Sprintf("Loading live target keys from %s for pseudo foreign key %s...", liveTableName, pseudo.Name))
				cache, err := loadTupleTokenSet(ctx, s.target, liveTableName, pseudo.ReferencedTargetPK, pseudoFKValidationBatchSize)
				if err != nil {
					return fmt.Errorf("validate pseudo foreign key %s on %s: load target keys from %s: %w", pseudo.Name, mappingState.mapping.TargetTable, liveTableName, err)
				}
				pseudoTargetTupleCaches[pseudo.ReferencedTargetTable] = cache
				s.validationStepLog("info", validationStepPseudoForeignKs, mappingState.mapping.TargetTable,
					fmt.Sprintf("Loaded %d live target keys from %s for pseudo foreign key %s", len(cache), liveTableName, pseudo.Name))
			}
		}
	}

	for _, mappingState := range state.mappings {
		if mappingState.mapped != nil {
			s.validationStepLog("info", validationStepMappedValues, mappingState.mapping.OriginTable,
				fmt.Sprintf("Scanning %s -> %s for mapped-value validation across %d column(s)...", mappingState.mapping.OriginTable, mappingState.mapping.TargetTable, len(mappingState.mapped.specs)))
		}
		if mappingState.realFK != nil {
			s.validationStepLog("info", validationStepRealForeignKeys, mappingState.mapping.OriginTable,
				fmt.Sprintf("Scanning %s -> %s for real foreign-key validation across %d foreign key(s)...", mappingState.mapping.OriginTable, mappingState.mapping.TargetTable, len(mappingState.realFK.specs)))
		}
		if mappingState.pseudo != nil {
			pseudoNames := make([]string, len(mappingState.pseudo.pseudos))
			for index, pseudo := range mappingState.pseudo.pseudos {
				pseudoNames[index] = pseudo.Name
			}
			s.validationStepLog("info", validationStepPseudoForeignKs, mappingState.mapping.OriginTable,
				fmt.Sprintf("Scanning %s -> %s for pseudo foreign keys: %s", mappingState.mapping.OriginTable, mappingState.mapping.TargetTable, joinCols(pseudoNames)))
		}

		useKeysetPagination := len(mappingState.pkColumns) > 0
		offset := 0
		var afterCursor []interface{}
		for {
			if err := ctx.Err(); err != nil {
				return err
			}

			req := port.FetchRowsRequest{
				Columns: append([]string(nil), mappingState.fetchColumns...),
				Limit:   pseudoFKValidationBatchSize,
			}
			if useKeysetPagination {
				req.OrderBy = append([]string(nil), mappingState.pkColumns...)
				if len(afterCursor) > 0 {
					req.After = append([]interface{}(nil), afterCursor...)
				}
			} else {
				req.Offset = offset
			}

			rows, err := s.origin.FetchRows(ctx, mappingState.mapping.OriginTable, req)
			if err != nil {
				return fmt.Errorf("validate shared row scans for %s -> %s: %w", mappingState.mapping.OriginTable, mappingState.mapping.TargetTable, err)
			}
			if len(rows) == 0 {
				break
			}

			for _, row := range rows {
				if mappingState.mapped != nil {
					if err := processMappedValidationRow(mappingState, row); err != nil {
						return err
					}
				}
				if mappingState.realFK != nil {
					processRealFKValidationRow(mappingState, row, realFKReferencedCaches)
				}
				if mappingState.pseudo != nil {
					if err := processPseudoValidationRow(mappingState, row, pseudoOriginTupleCaches, pseudoTargetTupleCaches); err != nil {
						return err
					}
				}
			}

			batchRows := int64(len(rows))
			updates := make([]validationStepUpdate, 0, len(visibleSteps))
			if mappingState.mapped != nil {
				mappingState.mapped.scannedRows += batchRows
				for mappingState.mapped.scannedRows >= mappingState.mapped.nextProgressLog {
					s.validationStepLog("info", validationStepMappedValues, mappingState.mapping.OriginTable,
						fmt.Sprintf("Validated %d rows for mapped values on %s -> %s", mappingState.mapped.scannedRows, mappingState.mapping.OriginTable, mappingState.mapping.TargetTable))
					mappingState.mapped.nextProgressLog += valueValidationProgressStride
				}
				if visibleSet[validationStepMappedValues] {
					processedByStep[validationStepMappedValues] += batchRows
					updates = append(updates, validationStepUpdate{
						StepID:    validationStepMappedValues,
						Status:    "running",
						Processed: processedByStep[validationStepMappedValues],
						Total:     state.mappedTotalRows,
						Unit:      "rows",
						Detail:    fmt.Sprintf("%s -> %s", mappingState.mapping.OriginTable, mappingState.mapping.TargetTable),
					})
				}
			}
			if mappingState.realFK != nil {
				mappingState.realFK.scannedRows += batchRows
				for mappingState.realFK.scannedRows >= mappingState.realFK.nextProgressLog {
					s.validationStepLog("info", validationStepRealForeignKeys, mappingState.mapping.OriginTable,
						fmt.Sprintf("Validated %d rows for real foreign keys on %s -> %s", mappingState.realFK.scannedRows, mappingState.mapping.OriginTable, mappingState.mapping.TargetTable))
					mappingState.realFK.nextProgressLog += fkValidationProgressStride
				}
				if visibleSet[validationStepRealForeignKeys] {
					processedByStep[validationStepRealForeignKeys] += batchRows
					updates = append(updates, validationStepUpdate{
						StepID:    validationStepRealForeignKeys,
						Status:    "running",
						Processed: processedByStep[validationStepRealForeignKeys],
						Total:     state.realFKTotalRows,
						Unit:      "rows",
						Detail:    fmt.Sprintf("%s -> %s", mappingState.mapping.OriginTable, mappingState.mapping.TargetTable),
					})
				}
			}
			if mappingState.pseudo != nil {
				mappingState.pseudo.scannedRows += batchRows
				for mappingState.pseudo.scannedRows >= mappingState.pseudo.nextProgressLog {
					s.validationStepLog("info", validationStepPseudoForeignKs, mappingState.mapping.OriginTable,
						fmt.Sprintf("Validated %d rows for pseudo foreign keys on %s -> %s", mappingState.pseudo.scannedRows, mappingState.mapping.OriginTable, mappingState.mapping.TargetTable))
					mappingState.pseudo.nextProgressLog += pseudoFKValidationProgressStride
				}
				if visibleSet[validationStepPseudoForeignKs] {
					processedByStep[validationStepPseudoForeignKs] += batchRows
					updates = append(updates, validationStepUpdate{
						StepID:    validationStepPseudoForeignKs,
						Status:    "running",
						Processed: processedByStep[validationStepPseudoForeignKs],
						Total:     state.pseudoTotalRows,
						Unit:      "rows",
						Detail:    fmt.Sprintf("%s -> %s", mappingState.mapping.OriginTable, mappingState.mapping.TargetTable),
					})
				}
			}
			if len(updates) > 0 {
				reporter.syncSteps(currentStepID, updates)
			}

			if useKeysetPagination {
				afterCursor = cursorValuesFromFetchedRow(rows[len(rows)-1], mappingState.pkColumns)
			} else {
				offset += pseudoFKValidationBatchSize
			}
		}

		if mappingState.mapped != nil {
			s.validationStepLog("info", validationStepMappedValues, mappingState.mapping.OriginTable,
				fmt.Sprintf("Finished mapped-value validation for %s -> %s (%d rows checked)", mappingState.mapping.OriginTable, mappingState.mapping.TargetTable, mappingState.mapped.scannedRows))
		}
		if mappingState.realFK != nil {
			s.validationStepLog("info", validationStepRealForeignKeys, mappingState.mapping.OriginTable,
				fmt.Sprintf("Finished real foreign-key validation for %s -> %s (%d rows checked)", mappingState.mapping.OriginTable, mappingState.mapping.TargetTable, mappingState.realFK.scannedRows))
		}
		if mappingState.pseudo != nil {
			s.validationStepLog("info", validationStepPseudoForeignKs, mappingState.mapping.OriginTable,
				fmt.Sprintf("Finished pseudo foreign key scan for %s -> %s (%d rows checked)", mappingState.mapping.OriginTable, mappingState.mapping.TargetTable, mappingState.pseudo.scannedRows))
		}
	}

	if state.mappedEnabled {
		state.mappedIssues = buildSharedMappedValidationIssues(state.mappings)
	}
	if state.realFKEnabled {
		state.realFKIssues = buildSharedRealFKValidationIssues(state.mappings, state.draftTables)
	}
	if state.pseudoEnabled {
		state.pseudoIssues = buildSharedPseudoValidationIssues(state.mappings)
	}
	state.scanned = true
	return nil
}

func processMappedValidationRow(mappingState *sharedRowValidationMapping, row map[string]interface{}) error {
	for _, spec := range mappingState.mapped.specs {
		finalValue, ok, err := validatedMappedValue(row, spec.mapping)
		if err != nil {
			issueID := buildValidationIssueID("transform_invalid", mappingState.mapping.OriginTable, mappingState.mapping.TargetTable, []string{spec.mapping.OriginColumn}, []string{spec.mapping.TargetColumn})
			mappingState.mapped.counts[issueID]++
			addValidationSample(mappingState.mapped.samples, issueID, row[spec.mapping.OriginColumn])
			continue
		}
		if rule.IsSkipRow(finalValue) {
			break
		}
		if !ok || finalValue == nil {
			continue
		}

		if spec.validateUUID && !valueIsValidUUID(finalValue) {
			issueID := buildValidationIssueID("invalid_uuid", mappingState.mapping.OriginTable, mappingState.mapping.TargetTable, []string{spec.mapping.OriginColumn}, []string{spec.mapping.TargetColumn})
			mappingState.mapped.counts[issueID]++
			addValidationSample(mappingState.mapped.samples, issueID, row[spec.mapping.OriginColumn])
		}
		if len(spec.enumLabels) > 0 && !enumAllowsValue(spec.enumLabels, finalValue) {
			issueID := buildValidationIssueID("invalid_enum", mappingState.mapping.OriginTable, mappingState.mapping.TargetTable, []string{spec.mapping.OriginColumn}, []string{spec.mapping.TargetColumn})
			mappingState.mapped.counts[issueID]++
			addValidationSample(mappingState.mapped.samples, issueID, row[spec.mapping.OriginColumn])
		}
		if spec.maxLength > 0 && valueExceedsLength(finalValue, spec.maxLength) {
			issueID := buildValidationIssueID("value_too_long", mappingState.mapping.OriginTable, mappingState.mapping.TargetTable, []string{spec.mapping.OriginColumn}, []string{spec.mapping.TargetColumn})
			mappingState.mapped.counts[issueID]++
			addValidationSample(mappingState.mapped.samples, issueID, row[spec.mapping.OriginColumn])
		}
	}
	return nil
}

func processRealFKValidationRow(
	mappingState *sharedRowValidationMapping,
	row map[string]interface{},
	referencedCaches map[string]map[string]bool,
) {
	for _, spec := range mappingState.realFK.specs {
		tuple := tupleInterfaceFromRow(row, spec.localOriginColumns)
		if tuple == nil {
			continue
		}
		if referencedCaches[spec.referencedOriginTable][migration.FormatPKToken(tuple)] {
			continue
		}
		issueID := buildValidationIssueID("fk_missing_reference", mappingState.mapping.OriginTable, mappingState.mapping.TargetTable, spec.localOriginColumns, spec.targetColumns)
		mappingState.realFK.missingCounts[issueID]++
		addValidationSample(mappingState.realFK.samples, issueID, migration.FormatPKToken(tuple))
	}
}

func processPseudoValidationRow(
	mappingState *sharedRowValidationMapping,
	row map[string]interface{},
	originTupleCaches map[string]map[string]bool,
	targetTupleCaches map[string]map[string]bool,
) error {
	for _, pseudo := range mappingState.pseudo.pseudos {
		targetTuple, state, err := pseudoTargetTupleFromRow(row, mappingState.pseudo.columnMappingsByTarget, pseudo)
		if err != nil {
			return fmt.Errorf("validate pseudo foreign key %s on %s -> %s: %w", pseudo.Name, mappingState.mapping.OriginTable, mappingState.mapping.TargetTable, err)
		}
		switch state {
		case pseudoTupleAllNull:
			continue
		case pseudoTuplePartialNull:
			if len(pseudo.LocalTargetColumns) > 1 {
				mappingState.pseudo.partialCounts[pseudo.IssueID]++
			}
			continue
		}

		if originTupleExists(originTupleCaches, row, pseudo) {
			continue
		}
		if tupleTokenExists(targetTupleCaches[pseudo.ReferencedTargetTable], targetTuple) {
			continue
		}
		mappingState.pseudo.missingCounts[pseudoMissingReferenceIssueID(pseudo)]++
	}
	return nil
}

func buildSharedMappedValidationIssues(mappings []*sharedRowValidationMapping) []entity.ValidationIssue {
	var issues []entity.ValidationIssue
	for _, mappingState := range mappings {
		if mappingState.mapped == nil {
			continue
		}
		for _, spec := range mappingState.mapped.specs {
			originColumns := []string{spec.mapping.OriginColumn}
			targetColumns := []string{spec.mapping.TargetColumn}

			transformIssueID := buildValidationIssueID("transform_invalid", mappingState.mapping.OriginTable, mappingState.mapping.TargetTable, originColumns, targetColumns)
			if count := mappingState.mapped.counts[transformIssueID]; count > 0 {
				issue := newBlockingValidationIssue(
					mappingState.mapping.OriginTable,
					mappingState.mapping.TargetTable,
					originColumns,
					targetColumns,
					"transform_invalid",
					count,
					fmt.Sprintf("%d rows in %s.%s -> %s.%s still fail the configured transform rules or target-type conversion", count, mappingState.mapping.OriginTable, spec.mapping.OriginColumn, mappingState.mapping.TargetTable, spec.mapping.TargetColumn),
				)
				enrichValidationIssue(&issue, mappingState.mapped.samples[transformIssueID], spec.mapping, spec.targetColumn, spec.enumLabels, spec.maxLength)
				issues = append(issues, issue)
			}

			uuidIssueID := buildValidationIssueID("invalid_uuid", mappingState.mapping.OriginTable, mappingState.mapping.TargetTable, originColumns, targetColumns)
			if count := mappingState.mapped.counts[uuidIssueID]; count > 0 {
				issue := newBlockingValidationIssue(
					mappingState.mapping.OriginTable,
					mappingState.mapping.TargetTable,
					originColumns,
					targetColumns,
					"invalid_uuid",
					count,
					fmt.Sprintf("%d rows in %s.%s -> %s.%s produce values that are not valid UUIDs", count, mappingState.mapping.OriginTable, spec.mapping.OriginColumn, mappingState.mapping.TargetTable, spec.mapping.TargetColumn),
				)
				enrichValidationIssue(&issue, mappingState.mapped.samples[uuidIssueID], spec.mapping, spec.targetColumn, spec.enumLabels, spec.maxLength)
				issues = append(issues, issue)
			}

			enumIssueID := buildValidationIssueID("invalid_enum", mappingState.mapping.OriginTable, mappingState.mapping.TargetTable, originColumns, targetColumns)
			if count := mappingState.mapped.counts[enumIssueID]; count > 0 {
				issue := newBlockingValidationIssue(
					mappingState.mapping.OriginTable,
					mappingState.mapping.TargetTable,
					originColumns,
					targetColumns,
					"invalid_enum",
					count,
					fmt.Sprintf("%d rows in %s.%s -> %s.%s produce values not present in target enum %s", count, mappingState.mapping.OriginTable, spec.mapping.OriginColumn, mappingState.mapping.TargetTable, spec.mapping.TargetColumn, spec.enumName),
				)
				enrichValidationIssue(&issue, mappingState.mapped.samples[enumIssueID], spec.mapping, spec.targetColumn, spec.enumLabels, spec.maxLength)
				issues = append(issues, issue)
			}

			lengthIssueID := buildValidationIssueID("value_too_long", mappingState.mapping.OriginTable, mappingState.mapping.TargetTable, originColumns, targetColumns)
			if count := mappingState.mapped.counts[lengthIssueID]; count > 0 {
				issue := newBlockingValidationIssue(
					mappingState.mapping.OriginTable,
					mappingState.mapping.TargetTable,
					originColumns,
					targetColumns,
					"value_too_long",
					count,
					fmt.Sprintf("%d rows in %s.%s -> %s.%s exceed the target length limit of %d characters", count, mappingState.mapping.OriginTable, spec.mapping.OriginColumn, mappingState.mapping.TargetTable, spec.mapping.TargetColumn, spec.maxLength),
				)
				enrichValidationIssue(&issue, mappingState.mapped.samples[lengthIssueID], spec.mapping, spec.targetColumn, spec.enumLabels, spec.maxLength)
				issues = append(issues, issue)
			}
		}
	}
	return issues
}

func buildSharedRealFKValidationIssues(
	mappings []*sharedRowValidationMapping,
	draftTables map[string]entity.TargetTableDraft,
) []entity.ValidationIssue {
	var issues []entity.ValidationIssue
	for _, mappingState := range mappings {
		if mappingState.realFK == nil {
			continue
		}
		for _, spec := range mappingState.realFK.specs {
			issueID := buildValidationIssueID("fk_missing_reference", mappingState.mapping.OriginTable, mappingState.mapping.TargetTable, spec.localOriginColumns, spec.targetColumns)
			if count := mappingState.realFK.missingCounts[issueID]; count > 0 {
				allowed := allowedMissingTupleResolutions(draftTables[mappingState.mapping.TargetTable], spec.targetColumns)
				issue := newBlockingValidationIssueWithID(
					issueID,
					mappingState.mapping.OriginTable,
					mappingState.mapping.TargetTable,
					spec.localOriginColumns,
					spec.targetColumns,
					"fk_missing_reference",
					count,
					fmt.Sprintf("%d rows in %s -> %s have foreign key %s values not found in referenced origin table %s", count, mappingState.mapping.OriginTable, mappingState.mapping.TargetTable, spec.name, spec.referencedOriginTable),
				)
				issue.AllowedResolutions = allowed
				issue.SampleValues = append([]string(nil), mappingState.realFK.samples[issueID]...)
				issues = append(issues, issue)
			}
		}
	}
	return issues
}

func buildSharedPseudoValidationIssues(mappings []*sharedRowValidationMapping) []entity.ValidationIssue {
	var issues []entity.ValidationIssue
	for _, mappingState := range mappings {
		if mappingState.pseudo == nil {
			continue
		}
		for _, pseudo := range mappingState.pseudo.pseudos {
			if count := mappingState.pseudo.partialCounts[pseudo.IssueID]; count > 0 {
				issues = append(issues, newValidationIssueWithID(
					pseudo.IssueID,
					mappingState.mapping.OriginTable,
					mappingState.mapping.TargetTable,
					pseudo.LocalOriginColumns,
					pseudo.LocalTargetColumns,
					"pseudo_fk_partial_tuple",
					count,
					fmt.Sprintf("%d rows in %s -> %s have partial values for pseudo foreign key %s (%s)", count, mappingState.mapping.OriginTable, mappingState.mapping.TargetTable, pseudo.Name, joinCols(pseudo.LocalTargetColumns)),
					allowedPartialTupleResolutions(mappingState.pseudo.targetTable, pseudo),
				))
			}

			missingIssueID := pseudoMissingReferenceIssueID(pseudo)
			if count := mappingState.pseudo.missingCounts[missingIssueID]; count > 0 {
				issues = append(issues, newValidationIssueWithID(
					missingIssueID,
					mappingState.mapping.OriginTable,
					mappingState.mapping.TargetTable,
					pseudo.LocalOriginColumns,
					pseudo.LocalTargetColumns,
					"pseudo_fk_missing_reference",
					count,
					fmt.Sprintf("%d rows in %s -> %s have pseudo foreign key %s tuples not found in migrated sources or existing target rows; runtime will %s", count, mappingState.mapping.OriginTable, mappingState.mapping.TargetTable, pseudo.Name, missingActionLabel(pseudo.OnMissingAction)),
					nil,
				))
			}
		}
	}
	return issues
}

func currentSharedRowValidationStep(state *sharedRowValidationState, visibleSteps []string) string {
	if state == nil || len(visibleSteps) == 0 {
		return ""
	}
	for _, stepID := range visibleSteps {
		if state.totalRowsForStep(stepID) > 0 {
			return stepID
		}
	}
	return visibleSteps[0]
}

func (s *sharedRowValidationState) totalRowsForStep(stepID string) int64 {
	if s == nil {
		return 0
	}
	switch stepID {
	case validationStepMappedValues:
		return s.mappedTotalRows
	case validationStepRealForeignKeys:
		return s.realFKTotalRows
	case validationStepPseudoForeignKs:
		return s.pseudoTotalRows
	default:
		return 0
	}
}

func validationMappingKey(mapping entity.TableMapping) string {
	return mapping.OriginTable + "->" + mapping.TargetTable
}

func (s *MigrationService) validateRealForeignKeys(
	ctx context.Context,
	mappings []entity.TableMapping,
	originSchema *entity.SchemaInfo,
	draft entity.TargetSchemaDraft,
	reporter *validationProgressReporter,
) ([]entity.ValidationIssue, error) {
	originPKs := buildOriginPKIndex(originSchema)
	if len(originPKs) == 0 {
		reporter.startStep(validationStepRealForeignKeys, 0, "rows", "")
		return nil, nil
	}

	mappingsByOrigin := make(map[string]entity.TableMapping, len(mappings))
	for _, mapping := range mappings {
		mappingsByOrigin[mapping.OriginTable] = mapping
	}
	draftTables := make(map[string]entity.TargetTableDraft, len(draft.Tables))
	for _, table := range draft.Tables {
		draftTables[table.Name] = table
	}

	totalRows := countRealFKValidationRows(mappings, originSchema, originPKs)
	reporter.startStep(validationStepRealForeignKeys, totalRows, "rows", "")
	s.validationStepLog("info", validationStepRealForeignKeys, "", "Starting real foreign-key validation scans...")
	referencedCaches := make(map[string]map[string]bool)
	var issues []entity.ValidationIssue
	var stepProcessed int64

	for _, mapping := range mappings {
		originTable, ok := FindTable(originSchema, mapping.OriginTable)
		if !ok || len(originTable.ForeignKeys) == 0 {
			continue
		}

		specs := buildRealFKValidationSpecs(mapping, originTable.ForeignKeys, originPKs, mappingsByOrigin)
		if len(specs) == 0 {
			continue
		}

		for _, spec := range specs {
			if _, ok := referencedCaches[spec.referencedOriginTable]; ok {
				continue
			}
			s.validationStepLog("info", validationStepRealForeignKeys, mapping.OriginTable,
				fmt.Sprintf("Loading referenced origin keys from %s for foreign-key validation...", spec.referencedOriginTable))
			cache, err := loadTupleTokenSet(ctx, s.origin, spec.referencedOriginTable, originPKs[spec.referencedOriginTable], pseudoFKValidationBatchSize)
			if err != nil {
				return nil, fmt.Errorf("validate foreign key %s on %s -> %s: load referenced origin keys from %s: %w", spec.name, mapping.OriginTable, mapping.TargetTable, spec.referencedOriginTable, err)
			}
			referencedCaches[spec.referencedOriginTable] = cache
			s.validationStepLog("info", validationStepRealForeignKeys, mapping.OriginTable,
				fmt.Sprintf("Loaded %d referenced origin keys from %s for foreign-key validation", len(cache), spec.referencedOriginTable))
		}

		pkColumns := originPKs[mapping.OriginTable]
		fetchColumns := validationFetchColumnsForMapping(mapping, pkColumns, realFKLocalColumns(specs))
		useKeysetPagination := len(pkColumns) > 0
		offset := 0
		var afterCursor []interface{}
		missingCounts := make(map[string]int64)
		samples := make(map[string][]string)
		var scannedRows int64
		nextProgressLog := int64(fkValidationProgressStride)
		s.validationStepLog("info", validationStepRealForeignKeys, mapping.OriginTable,
			fmt.Sprintf("Scanning %s -> %s for real foreign-key validation across %d foreign key(s)...", mapping.OriginTable, mapping.TargetTable, len(specs)))

		for {
			if err := ctx.Err(); err != nil {
				return nil, err
			}

			req := port.FetchRowsRequest{
				Columns: append([]string(nil), fetchColumns...),
				Limit:   pseudoFKValidationBatchSize,
			}
			if useKeysetPagination {
				req.OrderBy = append([]string(nil), pkColumns...)
				if len(afterCursor) > 0 {
					req.After = append([]interface{}(nil), afterCursor...)
				}
			} else {
				req.Offset = offset
			}

			rows, err := s.origin.FetchRows(ctx, mapping.OriginTable, req)
			if err != nil {
				return nil, fmt.Errorf("validate foreign keys for %s -> %s: %w", mapping.OriginTable, mapping.TargetTable, err)
			}
			if len(rows) == 0 {
				break
			}

			for _, row := range rows {
				scannedRows++
				for _, spec := range specs {
					tuple := tupleInterfaceFromRow(row, spec.localOriginColumns)
					if tuple == nil {
						continue
					}
					if referencedCaches[spec.referencedOriginTable][migration.FormatPKToken(tuple)] {
						continue
					}
					issueID := buildValidationIssueID("fk_missing_reference", mapping.OriginTable, mapping.TargetTable, spec.localOriginColumns, spec.targetColumns)
					missingCounts[issueID]++
					addValidationSample(samples, issueID, migration.FormatPKToken(tuple))
				}
			}
			stepProcessed += int64(len(rows))
			reporter.updateStep(validationStepRealForeignKeys, stepProcessed, totalRows, "rows", fmt.Sprintf("%s -> %s", mapping.OriginTable, mapping.TargetTable))
			for scannedRows >= nextProgressLog {
				s.validationStepLog("info", validationStepRealForeignKeys, mapping.OriginTable,
					fmt.Sprintf("Validated %d rows for real foreign keys on %s -> %s", scannedRows, mapping.OriginTable, mapping.TargetTable))
				nextProgressLog += fkValidationProgressStride
			}

			if useKeysetPagination {
				afterCursor = cursorValuesFromFetchedRow(rows[len(rows)-1], pkColumns)
			} else {
				offset += pseudoFKValidationBatchSize
			}
		}
		s.validationStepLog("info", validationStepRealForeignKeys, mapping.OriginTable,
			fmt.Sprintf("Finished real foreign-key validation for %s -> %s (%d rows checked)", mapping.OriginTable, mapping.TargetTable, scannedRows))

		for _, spec := range specs {
			issueID := buildValidationIssueID("fk_missing_reference", mapping.OriginTable, mapping.TargetTable, spec.localOriginColumns, spec.targetColumns)
			if count := missingCounts[issueID]; count > 0 {
				allowed := allowedMissingTupleResolutions(draftTables[mapping.TargetTable], spec.targetColumns)
				issue := newBlockingValidationIssueWithID(
					issueID,
					mapping.OriginTable,
					mapping.TargetTable,
					spec.localOriginColumns,
					spec.targetColumns,
					"fk_missing_reference",
					count,
					fmt.Sprintf("%d rows in %s -> %s have foreign key %s values not found in referenced origin table %s", count, mapping.OriginTable, mapping.TargetTable, spec.name, spec.referencedOriginTable),
				)
				issue.AllowedResolutions = allowed
				issue.SampleValues = append([]string(nil), samples[issueID]...)
				issues = append(issues, issue)
			}
		}
	}

	return issues, nil
}

func (s *MigrationService) validatePseudoForeignKeys(
	ctx context.Context,
	mappings []entity.TableMapping,
	originSchema *entity.SchemaInfo,
	targetSchema *entity.SchemaInfo,
	draft entity.TargetSchemaDraft,
	reporter *validationProgressReporter,
) ([]entity.ValidationIssue, error) {
	totalRows := countPseudoFKValidationRows(mappings, originSchema, draft)
	reporter.startStep(validationStepPseudoForeignKs, totalRows, "rows", "")
	if !draftHasPseudoForeignKeys(draft) {
		return nil, nil
	}

	plan, err := migration.BuildPlan(mappings, originSchema, draft)
	if err != nil {
		return nil, err
	}
	if err := s.validatePseudoFKAmbiguity(ctx, plan); err != nil {
		return nil, err
	}

	draftByName := make(map[string]entity.TargetTableDraft, len(draft.Tables))
	for _, table := range draft.Tables {
		draftByName[table.Name] = table
	}
	liveTargetTables := resolveLiveTargetTableNames(draft, targetSchema)
	originPKs := buildOriginPKIndex(originSchema)

	originTupleCaches := make(map[string]map[string]bool)
	targetTupleCaches := make(map[string]map[string]bool)
	for _, step := range plan.Steps {
		for _, pseudo := range step.PseudoForeignKeys {
			for _, lookup := range pseudo.OriginLookups() {
				originTable := lookup.OriginTable
				if _, ok := originTupleCaches[originTable]; ok {
					continue
				}
				pkColumns := originPKs[originTable]
				s.validationStepLog("info", validationStepPseudoForeignKs, step.TableMapping.TargetTable,
					fmt.Sprintf("Loading pseudo foreign key reference keys from origin %s for %s...", originTable, pseudo.Name))
				cache, err := loadTupleTokenSet(ctx, s.origin, originTable, pkColumns, pseudoFKValidationBatchSize)
				if err != nil {
					return nil, fmt.Errorf("validate pseudo foreign key %s on %s: load origin keys from %s: %w", pseudo.Name, step.TableMapping.TargetTable, originTable, err)
				}
				originTupleCaches[originTable] = cache
				s.validationStepLog("info", validationStepPseudoForeignKs, step.TableMapping.TargetTable,
					fmt.Sprintf("Loaded %d pseudo foreign key reference keys from origin %s for %s", len(cache), originTable, pseudo.Name))
			}
			if _, ok := targetTupleCaches[pseudo.ReferencedTargetTable]; ok {
				continue
			}
			liveTableName, ok := liveTargetTables[pseudo.ReferencedTargetTable]
			if !ok {
				targetTupleCaches[pseudo.ReferencedTargetTable] = map[string]bool{}
				s.validationStepLog("info", validationStepPseudoForeignKs, step.TableMapping.TargetTable,
					fmt.Sprintf("Skipping live target fallback scan for pseudo foreign key %s because %s does not exist yet", pseudo.Name, pseudo.ReferencedTargetTable))
				continue
			}
			s.validationStepLog("info", validationStepPseudoForeignKs, step.TableMapping.TargetTable,
				fmt.Sprintf("Loading live target keys from %s for pseudo foreign key %s...", liveTableName, pseudo.Name))
			cache, err := loadTupleTokenSet(ctx, s.target, liveTableName, pseudo.ReferencedTargetPK, pseudoFKValidationBatchSize)
			if err != nil {
				return nil, fmt.Errorf("validate pseudo foreign key %s on %s: load target keys from %s: %w", pseudo.Name, step.TableMapping.TargetTable, liveTableName, err)
			}
			targetTupleCaches[pseudo.ReferencedTargetTable] = cache
			s.validationStepLog("info", validationStepPseudoForeignKs, step.TableMapping.TargetTable,
				fmt.Sprintf("Loaded %d live target keys from %s for pseudo foreign key %s", len(cache), liveTableName, pseudo.Name))
		}
	}

	var issues []entity.ValidationIssue
	var stepProcessed int64
	for _, step := range plan.Steps {
		if len(step.PseudoForeignKeys) == 0 {
			continue
		}

		mapping := step.TableMapping
		pkColumns := originPKs[mapping.OriginTable]
		columnMappingsByTarget := make(map[string]entity.ColumnMapping, len(mapping.ColumnMappings))
		fetchColumns := append([]string(nil), pkColumns...)
		fetchColumnSeen := make(map[string]bool, len(fetchColumns))
		for _, column := range fetchColumns {
			fetchColumnSeen[column] = true
		}
		for _, columnMapping := range mapping.ColumnMappings {
			columnMappingsByTarget[columnMapping.TargetColumn] = columnMapping
		}
		for _, pseudo := range step.PseudoForeignKeys {
			for _, originColumn := range pseudo.LocalOriginColumns {
				if fetchColumnSeen[originColumn] {
					continue
				}
				fetchColumnSeen[originColumn] = true
				fetchColumns = append(fetchColumns, originColumn)
			}
		}

		useKeysetPagination := len(pkColumns) > 0
		offset := 0
		var afterCursor []interface{}
		partialCounts := make(map[string]int64)
		missingCounts := make(map[string]int64)
		pseudoNames := make([]string, len(step.PseudoForeignKeys))
		for index, pseudo := range step.PseudoForeignKeys {
			pseudoNames[index] = pseudo.Name
		}
		s.validationStepLog("info", validationStepPseudoForeignKs, mapping.OriginTable,
			fmt.Sprintf("Scanning %s -> %s for pseudo foreign keys: %s", mapping.OriginTable, mapping.TargetTable, joinCols(pseudoNames)))
		var scannedRows int64
		nextProgressLog := int64(pseudoFKValidationProgressStride)

		for {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			req := port.FetchRowsRequest{
				Columns: fetchColumns,
				Limit:   pseudoFKValidationBatchSize,
			}
			if useKeysetPagination {
				req.OrderBy = append([]string(nil), pkColumns...)
				if len(afterCursor) > 0 {
					req.After = append([]interface{}(nil), afterCursor...)
				}
			} else {
				req.Offset = offset
			}

			rows, err := s.origin.FetchRows(ctx, mapping.OriginTable, req)
			if err != nil {
				return nil, fmt.Errorf("validate pseudo foreign keys for %s -> %s: %w", mapping.OriginTable, mapping.TargetTable, err)
			}
			if len(rows) == 0 {
				break
			}

			for _, row := range rows {
				scannedRows++
				for _, pseudo := range step.PseudoForeignKeys {
					targetTuple, state, err := pseudoTargetTupleFromRow(row, columnMappingsByTarget, pseudo)
					if err != nil {
						return nil, fmt.Errorf("validate pseudo foreign key %s on %s -> %s: %w", pseudo.Name, mapping.OriginTable, mapping.TargetTable, err)
					}
					switch state {
					case pseudoTupleAllNull:
						continue
					case pseudoTuplePartialNull:
						if len(pseudo.LocalTargetColumns) > 1 {
							partialCounts[pseudo.IssueID]++
						}
						continue
					}

					if originTupleExists(originTupleCaches, row, pseudo) {
						continue
					}
					if tupleTokenExists(targetTupleCaches[pseudo.ReferencedTargetTable], targetTuple) {
						continue
					}
					missingCounts[pseudoMissingReferenceIssueID(pseudo)]++
				}
			}
			stepProcessed += int64(len(rows))
			reporter.updateStep(validationStepPseudoForeignKs, stepProcessed, totalRows, "rows", fmt.Sprintf("%s -> %s", mapping.OriginTable, mapping.TargetTable))
			for scannedRows >= nextProgressLog {
				s.validationStepLog("info", validationStepPseudoForeignKs, mapping.OriginTable,
					fmt.Sprintf("Validated %d rows for pseudo foreign keys on %s -> %s", scannedRows, mapping.OriginTable, mapping.TargetTable))
				nextProgressLog += pseudoFKValidationProgressStride
			}

			if useKeysetPagination {
				afterCursor = cursorValuesFromFetchedRow(rows[len(rows)-1], pkColumns)
			} else {
				offset += pseudoFKValidationBatchSize
			}
		}
		s.validationStepLog("info", validationStepPseudoForeignKs, mapping.OriginTable,
			fmt.Sprintf("Finished pseudo foreign key scan for %s -> %s (%d rows checked)", mapping.OriginTable, mapping.TargetTable, scannedRows))

		targetTable := draftByName[mapping.TargetTable]
		for _, pseudo := range step.PseudoForeignKeys {
			if count := partialCounts[pseudo.IssueID]; count > 0 {
				issues = append(issues, newValidationIssueWithID(
					pseudo.IssueID,
					mapping.OriginTable,
					mapping.TargetTable,
					pseudo.LocalOriginColumns,
					pseudo.LocalTargetColumns,
					"pseudo_fk_partial_tuple",
					count,
					fmt.Sprintf("%d rows in %s -> %s have partial values for pseudo foreign key %s (%s)", count, mapping.OriginTable, mapping.TargetTable, pseudo.Name, joinCols(pseudo.LocalTargetColumns)),
					allowedPartialTupleResolutions(targetTable, pseudo),
				))
			}

			missingIssueID := pseudoMissingReferenceIssueID(pseudo)
			if count := missingCounts[missingIssueID]; count > 0 {
				issues = append(issues, newValidationIssueWithID(
					missingIssueID,
					mapping.OriginTable,
					mapping.TargetTable,
					pseudo.LocalOriginColumns,
					pseudo.LocalTargetColumns,
					"pseudo_fk_missing_reference",
					count,
					fmt.Sprintf("%d rows in %s -> %s have pseudo foreign key %s tuples not found in migrated sources or existing target rows; runtime will %s", count, mapping.OriginTable, mapping.TargetTable, pseudo.Name, missingActionLabel(pseudo.OnMissingAction)),
					nil,
				))
			}
		}
	}

	return issues, nil
}

func draftHasPseudoForeignKeys(draft entity.TargetSchemaDraft) bool {
	for _, table := range draft.Tables {
		if len(table.PseudoForeignKeys) > 0 {
			return true
		}
	}
	return false
}

func resolveLiveTargetTableNames(
	draft entity.TargetSchemaDraft,
	targetSchema *entity.SchemaInfo,
) map[string]string {
	resolved := make(map[string]string, len(draft.Tables))
	for _, table := range draft.Tables {
		if table.LiveName != "" {
			if _, ok := FindTable(targetSchema, table.LiveName); ok {
				resolved[table.Name] = table.LiveName
				continue
			}
		}
		if _, ok := FindTable(targetSchema, table.Name); ok {
			resolved[table.Name] = table.Name
		}
	}
	return resolved
}

func allowedPartialTupleResolutions(
	table entity.TargetTableDraft,
	pseudo entity.CompiledPseudoFKPlan,
) []string {
	allowed := []string{entity.ValidationResolutionSkipRow}
	allNullable := true
	for _, columnName := range pseudo.LocalTargetColumns {
		column, ok := findDraftColumnByName(table, columnName)
		if !ok || !column.IsNullable {
			allNullable = false
			break
		}
	}
	if allNullable {
		allowed = append(allowed, entity.ValidationResolutionNullTuple)
	}
	if !pseudo.CreateRealConstraint {
		allowed = append(allowed, entity.ValidationResolutionIgnore)
	}
	return allowed
}

func allowedMissingTupleResolutions(table entity.TargetTableDraft, targetColumns []string) []string {
	allowed := []string{entity.ValidationResolutionSkipRow}
	allNullable := true
	for _, columnName := range targetColumns {
		column, ok := findDraftColumnByName(table, columnName)
		if !ok || !column.IsNullable {
			allNullable = false
			break
		}
	}
	if allNullable {
		allowed = append(allowed, entity.ValidationResolutionNullTuple)
	}
	return allowed
}

type pseudoTupleState int

const (
	pseudoTupleAllNull pseudoTupleState = iota
	pseudoTuplePartialNull
	pseudoTupleFull
)

func pseudoTargetTupleFromRow(
	row map[string]interface{},
	columnMappingsByTarget map[string]entity.ColumnMapping,
	pseudo entity.CompiledPseudoFKPlan,
) ([]interface{}, pseudoTupleState, error) {
	values := make([]interface{}, len(pseudo.LocalTargetColumns))
	nulls := 0
	for index, targetColumn := range pseudo.LocalTargetColumns {
		columnMapping, ok := columnMappingsByTarget[targetColumn]
		if !ok {
			return nil, pseudoTupleAllNull, fmt.Errorf("target column %s is not mapped directly", targetColumn)
		}
		value := row[columnMapping.OriginColumn]
		if strings.TrimSpace(columnMapping.TransformExpression) != "" || len(columnMapping.TransformRules) > 0 {
			transformed, err := rule.ApplyTransforms(value, columnMapping.TransformExpression, columnMapping.TransformRules, columnMapping.TargetType)
			if err != nil {
				return nil, pseudoTupleAllNull, fmt.Errorf("column %s: %w", columnMapping.OriginColumn, err)
			}
			if rule.IsSkipRow(transformed) {
				return values, pseudoTupleAllNull, nil
			}
			value = transformed
		}
		if value == nil {
			nulls++
		}
		values[index] = value
	}
	switch {
	case nulls == len(values):
		return values, pseudoTupleAllNull, nil
	case nulls > 0:
		return values, pseudoTuplePartialNull, nil
	default:
		return values, pseudoTupleFull, nil
	}
}

func originTupleExists(
	caches map[string]map[string]bool,
	row map[string]interface{},
	pseudo entity.CompiledPseudoFKPlan,
) bool {
	for _, lookup := range pseudo.OriginLookups() {
		tuple := tupleInterfaceFromRow(row, lookup.LocalOriginColumns)
		if tuple == nil {
			continue
		}
		if caches[lookup.OriginTable][migration.FormatPKToken(tuple)] {
			return true
		}
	}
	return false
}

func tupleTokenExists(cache map[string]bool, tuple []interface{}) bool {
	if len(cache) == 0 {
		return false
	}
	value := tupleInterfaceFromValues(tuple)
	if value == nil {
		return false
	}
	return cache[migration.FormatPKToken(value)]
}

func tupleInterfaceFromRow(row map[string]interface{}, columns []string) interface{} {
	if len(columns) == 0 {
		return nil
	}
	if len(columns) == 1 {
		return row[columns[0]]
	}

	values := make([]interface{}, len(columns))
	for index, column := range columns {
		value, ok := row[column]
		if !ok || value == nil {
			return nil
		}
		values[index] = value
	}
	return values
}

func tupleInterfaceFromValues(values []interface{}) interface{} {
	if len(values) == 0 {
		return nil
	}
	if len(values) == 1 {
		return values[0]
	}
	for _, value := range values {
		if value == nil {
			return nil
		}
	}
	return append([]interface{}(nil), values...)
}

func loadTupleTokenSet(
	ctx context.Context,
	db port.DatabasePort,
	tableName string,
	columns []string,
	batchSize int,
) (map[string]bool, error) {
	if len(columns) == 0 {
		return map[string]bool{}, nil
	}

	cache := make(map[string]bool)
	var afterCursor []interface{}
	for {
		req := port.FetchRowsRequest{
			Columns: append([]string(nil), columns...),
			OrderBy: append([]string(nil), columns...),
			Limit:   batchSize,
		}
		if len(afterCursor) > 0 {
			req.After = append([]interface{}(nil), afterCursor...)
		}

		rows, err := db.FetchRows(ctx, tableName, req)
		if err != nil {
			return nil, err
		}
		if len(rows) == 0 {
			break
		}

		for _, row := range rows {
			tuple := tupleInterfaceFromRow(row, columns)
			if tuple == nil {
				continue
			}
			cache[migration.FormatPKToken(tuple)] = true
		}
		afterCursor = cursorValuesFromFetchedRow(rows[len(rows)-1], columns)
	}

	return cache, nil
}

func buildMappedColumnValidationSpecs(
	mapping entity.TableMapping,
	targetTable entity.TargetTableDraft,
	enumLabels map[string]map[string]bool,
) []mappedColumnValidationSpec {
	targetColumns := make(map[string]entity.TargetColumnDraft, len(targetTable.Columns))
	for _, column := range targetTable.Columns {
		targetColumns[column.Name] = column
	}

	var specs []mappedColumnValidationSpec
	for _, columnMapping := range mapping.ColumnMappings {
		targetColumn, ok := targetColumns[columnMapping.TargetColumn]
		if !ok {
			continue
		}

		spec := mappedColumnValidationSpec{
			mapping:      columnMapping,
			targetColumn: targetColumn,
			enumName:     targetColumn.EnumType,
			enumLabels:   enumLabels[targetColumn.EnumType],
			validateUUID: isUUIDTypeName(targetColumn.DataType),
		}
		if maxLength, ok := targetStringLengthLimit(targetColumn.DataType); ok {
			spec.maxLength = maxLength
		}
		if strings.TrimSpace(columnMapping.TransformExpression) != "" || len(columnMapping.TransformRules) > 0 {
			spec.validateRules = true
		}
		if spec.validateRules || spec.maxLength > 0 || spec.validateUUID || len(spec.enumLabels) > 0 {
			specs = append(specs, spec)
		}
	}

	return specs
}

func validatedMappedValue(row map[string]interface{}, mapping entity.ColumnMapping) (interface{}, bool, error) {
	value := row[mapping.OriginColumn]
	if len(mapping.TransformRules) == 0 && strings.TrimSpace(mapping.TransformExpression) == "" {
		return value, true, nil
	}

	transformed, err := rule.ApplyTransforms(value, mapping.TransformExpression, mapping.TransformRules, mapping.TargetType)
	if err != nil {
		return nil, false, err
	}
	return transformed, true, nil
}

func addValidationSample(samples map[string][]string, issueID string, value interface{}) {
	if issueID == "" {
		return
	}
	sample := validationSampleValue(value)
	existing := samples[issueID]
	for _, current := range existing {
		if current == sample {
			return
		}
	}
	if len(existing) >= validationSampleLimit {
		return
	}
	samples[issueID] = append(existing, sample)
}

func validationSampleValue(value interface{}) string {
	switch current := value.(type) {
	case nil:
		return "NULL"
	case string:
		return current
	case []byte:
		return string(current)
	default:
		return fmt.Sprint(value)
	}
}

func enrichValidationIssue(
	issue *entity.ValidationIssue,
	samples []string,
	mapping entity.ColumnMapping,
	targetColumn entity.TargetColumnDraft,
	enumLabels map[string]bool,
	maxLength int,
) {
	issue.SampleValues = append([]string(nil), samples...)
	expression, rules := suggestedTransformsForIssue(issue.IssueType, mapping, targetColumn, enumLabels, maxLength, samples)
	issue.SuggestedTransformExpression = expression
	if len(rules) > 0 {
		issue.SuggestedTransformRules = append([]entity.TransformRule(nil), rules...)
	}
}

func suggestedTransformsForIssue(
	issueType string,
	mapping entity.ColumnMapping,
	targetColumn entity.TargetColumnDraft,
	enumLabels map[string]bool,
	maxLength int,
	samples []string,
) (string, []entity.TransformRule) {
	targetType := strings.TrimSpace(targetColumn.DataType)
	targetCat := rule.NormalizeType(targetType)

	switch issueType {
	case "transform_invalid", "type_mismatch":
		if strings.EqualFold(targetType, "uuid") {
			return "trim | lower", []entity.TransformRule{
				{MatchType: "regex", OriginValue: `(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[1-8][0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`, TargetValue: rule.TransformTargetValueKeep},
				{MatchType: "default", OriginValue: "*", TargetValue: rule.TransformTargetValueNull},
			}
		}
		if targetCat == "bool" {
			return suggestedBoolTransforms(samples)
		}
		if targetCat == "date" && samplesLookLikeSlashDates(samples) {
			return `trim | parse_date("02/01/2006","01/02/2006","02/01/2006 15:04:05","01/02/2006 15:04:05","2006-01-02","2006-01-02 15:04:05")`, nil
		}
		if targetCat == "int" || targetCat == "float" {
			return "trim | empty_to_null", nil
		}
	case "invalid_uuid":
		return "trim | lower", []entity.TransformRule{
			{MatchType: "regex", OriginValue: `(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[1-8][0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`, TargetValue: rule.TransformTargetValueKeep},
			{MatchType: "default", OriginValue: "*", TargetValue: rule.TransformTargetValueNull},
		}
	case "invalid_enum":
		return suggestedEnumTransforms(samples, enumLabels)
	case "value_too_long":
		if maxLength > 0 && samplesFitAfterTrim(samples, maxLength) {
			return "trim", nil
		}
	case "empty_numeric":
		return "trim | empty_to_null", nil
	case "zero_date":
		return "", []entity.TransformRule{
			{MatchType: "exact", OriginValue: "0000-00-00", TargetValue: rule.TransformTargetValueNull},
			{MatchType: "exact", OriginValue: "0000-00-00 00:00:00", TargetValue: rule.TransformTargetValueNull},
		}
	}

	return "", nil
}

func suggestedBoolTransforms(samples []string) (string, []entity.TransformRule) {
	normalizedRules := make([]entity.TransformRule, 0, len(samples)+2)
	seen := make(map[string]bool)
	for _, sample := range samples {
		normalized := strings.ToLower(strings.TrimSpace(sample))
		if normalized == "" {
			continue
		}
		mapped, ok := rule.LookupBoolMapping(normalized)
		if !ok || seen[normalized] {
			continue
		}
		seen[normalized] = true
		targetValue := "false"
		if mapped {
			targetValue = "true"
		}
		normalizedRules = append(normalizedRules, entity.TransformRule{
			MatchType:   "exact",
			OriginValue: normalized,
			TargetValue: targetValue,
		})
	}
	if len(normalizedRules) == 0 {
		return "", nil
	}
	rules := []entity.TransformRule{{MatchType: "convert"}}
	rules = append(rules, normalizedRules...)
	rules = append(rules, entity.TransformRule{MatchType: "default", OriginValue: "*", TargetValue: rule.TransformTargetValueNull})
	return "trim | lower", rules
}

func suggestedEnumTransforms(samples []string, enumLabels map[string]bool) (string, []entity.TransformRule) {
	if len(enumLabels) == 0 {
		return "", nil
	}
	expressionParts := []string{}
	if samplesNeedTrim(samples) {
		expressionParts = append(expressionParts, "trim")
	}

	lowercaseLabels := true
	uppercaseLabels := true
	for label := range enumLabels {
		if label != strings.ToLower(label) {
			lowercaseLabels = false
		}
		if label != strings.ToUpper(label) {
			uppercaseLabels = false
		}
	}

	rules := []entity.TransformRule{}
	seen := make(map[string]bool)
	for _, sample := range samples {
		trimmed := strings.TrimSpace(sample)
		for label := range enumLabels {
			if !strings.EqualFold(trimmed, label) {
				continue
			}
			normalized := trimmed
			if lowercaseLabels {
				normalized = strings.ToLower(normalized)
			} else if uppercaseLabels {
				normalized = strings.ToUpper(normalized)
			}
			key := normalized + "->" + label
			if seen[key] {
				continue
			}
			seen[key] = true
			rules = append(rules, entity.TransformRule{
				MatchType:   "exact",
				OriginValue: normalized,
				TargetValue: label,
			})
			break
		}
	}
	if len(rules) == 0 {
		for _, sample := range samples {
			normalized := strings.TrimSpace(sample)
			if normalized == "" {
				continue
			}
			key := normalized + "->NULL"
			if seen[key] {
				continue
			}
			seen[key] = true
			rules = append(rules, entity.TransformRule{
				MatchType:   "exact",
				OriginValue: normalized,
				TargetValue: rule.TransformTargetValueNull,
			})
		}
		if len(rules) == 0 {
			return "", nil
		}
	}
	if lowercaseLabels {
		expressionParts = append(expressionParts, "lower")
	} else if uppercaseLabels {
		expressionParts = append(expressionParts, "upper")
	}
	return strings.Join(expressionParts, " | "), rules
}

func samplesNeedTrim(samples []string) bool {
	for _, sample := range samples {
		if sample != strings.TrimSpace(sample) {
			return true
		}
	}
	return false
}

func samplesLookLikeSlashDates(samples []string) bool {
	for _, sample := range samples {
		trimmed := strings.TrimSpace(sample)
		if strings.Contains(trimmed, "/") {
			return true
		}
	}
	return false
}

func samplesFitAfterTrim(samples []string, maxLength int) bool {
	for _, sample := range samples {
		if utf8.RuneCountInString(sample) > maxLength && utf8.RuneCountInString(strings.TrimSpace(sample)) <= maxLength {
			return true
		}
	}
	return false
}

func buildDraftEnumLabelIndex(enums []entity.EnumInfo) map[string]map[string]bool {
	index := make(map[string]map[string]bool, len(enums))
	for _, enumInfo := range enums {
		labels := make(map[string]bool, len(enumInfo.Labels))
		for _, label := range enumInfo.Labels {
			labels[label] = true
		}
		index[enumInfo.Name] = labels
	}
	return index
}

func valueAsString(value interface{}) (string, bool) {
	switch current := value.(type) {
	case nil:
		return "", false
	case string:
		return current, true
	case []byte:
		return string(current), true
	default:
		return fmt.Sprint(value), true
	}
}

func valueIsValidUUID(value interface{}) bool {
	text, ok := valueAsString(value)
	if !ok {
		return false
	}
	text = strings.TrimSpace(text)
	if text == "" {
		return false
	}
	_, err := uuid.Parse(text)
	return err == nil
}

func enumAllowsValue(labels map[string]bool, value interface{}) bool {
	text, ok := valueAsString(value)
	if !ok {
		return false
	}
	return labels[text]
}

func valueExceedsLength(value interface{}, limit int) bool {
	text, ok := valueAsString(value)
	if !ok {
		return false
	}
	return utf8.RuneCountInString(text) > limit
}

func isUUIDTypeName(dataType string) bool {
	return strings.EqualFold(strings.TrimSpace(dataType), "uuid")
}

func targetStringLengthLimit(dataType string) (int, bool) {
	matches := boundedStringTypePattern.FindStringSubmatch(strings.TrimSpace(dataType))
	if len(matches) != 2 {
		return 0, false
	}
	limit, err := strconv.Atoi(matches[1])
	if err != nil || limit <= 0 {
		return 0, false
	}
	return limit, true
}

func validationFetchColumnsForMapping(mapping entity.TableMapping, pkColumns []string, extraColumns []string) []string {
	seen := make(map[string]bool, len(pkColumns)+len(mapping.ColumnMappings)+len(extraColumns))
	columns := make([]string, 0, len(pkColumns)+len(mapping.ColumnMappings)+len(extraColumns))
	for _, column := range pkColumns {
		if seen[column] {
			continue
		}
		seen[column] = true
		columns = append(columns, column)
	}
	for _, columnMapping := range mapping.ColumnMappings {
		if seen[columnMapping.OriginColumn] {
			continue
		}
		seen[columnMapping.OriginColumn] = true
		columns = append(columns, columnMapping.OriginColumn)
	}
	for _, column := range extraColumns {
		if seen[column] {
			continue
		}
		seen[column] = true
		columns = append(columns, column)
	}
	return columns
}

func buildRealFKValidationSpecs(
	mapping entity.TableMapping,
	foreignKeys []entity.FKInfo,
	originPKs map[string][]string,
	mappingsByOrigin map[string]entity.TableMapping,
) []realFKValidationSpec {
	targetColumnByOrigin := make(map[string]string, len(mapping.ColumnMappings))
	for _, columnMapping := range mapping.ColumnMappings {
		targetColumnByOrigin[columnMapping.OriginColumn] = columnMapping.TargetColumn
	}

	var specs []realFKValidationSpec
	for _, fk := range foreignKeys {
		if _, ok := mappingsByOrigin[fk.ReferencedTable]; !ok {
			continue
		}

		localOriginColumns, ok := orderedLocalColumnsForForeignKey(fk, originPKs)
		if !ok || len(localOriginColumns) == 0 {
			continue
		}

		targetColumns := make([]string, 0, len(localOriginColumns))
		skip := false
		for _, originColumn := range localOriginColumns {
			targetColumn, ok := targetColumnByOrigin[originColumn]
			if !ok {
				skip = true
				break
			}
			targetColumns = append(targetColumns, targetColumn)
		}
		if skip {
			continue
		}

		name := fk.ConstraintName
		if strings.TrimSpace(name) == "" {
			name = strings.Join(localOriginColumns, ", ")
		}
		specs = append(specs, realFKValidationSpec{
			name:                  name,
			referencedOriginTable: fk.ReferencedTable,
			localOriginColumns:    localOriginColumns,
			targetColumns:         targetColumns,
		})
	}

	return specs
}

func orderedLocalColumnsForForeignKey(
	fk entity.FKInfo,
	originPKs map[string][]string,
) ([]string, bool) {
	localColumns := fk.LocalColumns()
	remoteColumns := fk.RemoteColumns()
	if len(localColumns) == 0 {
		return nil, false
	}

	referencedPK := originPKs[fk.ReferencedTable]
	if len(referencedPK) == 0 {
		return nil, false
	}

	if len(referencedPK) == 1 && len(localColumns) == 1 {
		return append([]string(nil), localColumns...), true
	}
	if len(localColumns) != len(remoteColumns) {
		return nil, false
	}

	localByRemote := make(map[string]string, len(remoteColumns))
	for index, remoteColumn := range remoteColumns {
		localByRemote[remoteColumn] = localColumns[index]
	}

	orderedLocal := make([]string, 0, len(referencedPK))
	for _, remotePKColumn := range referencedPK {
		localColumn, ok := localByRemote[remotePKColumn]
		if !ok {
			return nil, false
		}
		orderedLocal = append(orderedLocal, localColumn)
	}

	return orderedLocal, true
}

func realFKLocalColumns(specs []realFKValidationSpec) []string {
	var columns []string
	for _, spec := range specs {
		columns = append(columns, spec.localOriginColumns...)
	}
	return columns
}

func cursorValuesFromFetchedRow(row map[string]interface{}, columns []string) []interface{} {
	if len(columns) == 0 {
		return nil
	}
	values := make([]interface{}, len(columns))
	for index, column := range columns {
		values[index] = row[column]
	}
	return values
}

func buildOriginPKIndex(schema *entity.SchemaInfo) map[string][]string {
	index := make(map[string][]string)
	if schema == nil {
		return index
	}
	for _, table := range schema.Tables {
		if len(table.PrimaryKey) == 0 {
			continue
		}
		index[table.Name] = append([]string(nil), table.PrimaryKey...)
	}
	return index
}

func findDraftColumnByName(table entity.TargetTableDraft, name string) (entity.TargetColumnDraft, bool) {
	for _, column := range table.Columns {
		if column.Name == name {
			return column, true
		}
	}
	return entity.TargetColumnDraft{}, false
}

func pseudoMissingReferenceIssueID(pseudo entity.CompiledPseudoFKPlan) string {
	return strings.Replace(pseudo.IssueID, "pseudo_fk_partial_tuple:", "pseudo_fk_missing_reference:", 1)
}

func missingActionLabel(action string) string {
	switch action {
	case entity.PseudoFKOnMissingSetNull:
		return "set the full tuple to NULL"
	case entity.PseudoFKOnMissingKeepOld:
		return "keep the existing tuple values"
	default:
		return action
	}
}

func newValidationIssue(
	originTable string,
	targetTable string,
	originColumns []string,
	targetColumns []string,
	issueType string,
	affectedRows int64,
	message string,
	allowedResolutions []string,
) entity.ValidationIssue {
	return newValidationIssueWithID(
		buildValidationIssueID(issueType, originTable, targetTable, originColumns, targetColumns),
		originTable,
		targetTable,
		originColumns,
		targetColumns,
		issueType,
		affectedRows,
		message,
		allowedResolutions,
	)
}

func newBlockingValidationIssue(
	originTable string,
	targetTable string,
	originColumns []string,
	targetColumns []string,
	issueType string,
	affectedRows int64,
	message string,
) entity.ValidationIssue {
	return newBlockingValidationIssueWithID(
		buildValidationIssueID(issueType, originTable, targetTable, originColumns, targetColumns),
		originTable,
		targetTable,
		originColumns,
		targetColumns,
		issueType,
		affectedRows,
		message,
	)
}

func newBlockingValidationIssueWithID(
	issueID string,
	originTable string,
	targetTable string,
	originColumns []string,
	targetColumns []string,
	issueType string,
	affectedRows int64,
	message string,
) entity.ValidationIssue {
	issue := newValidationIssueWithID(
		issueID,
		originTable,
		targetTable,
		originColumns,
		targetColumns,
		issueType,
		affectedRows,
		message,
		nil,
	)
	issue.Blocking = true
	return issue
}

func newValidationIssueWithID(
	issueID string,
	originTable string,
	targetTable string,
	originColumns []string,
	targetColumns []string,
	issueType string,
	affectedRows int64,
	message string,
	allowedResolutions []string,
) entity.ValidationIssue {
	issue := entity.ValidationIssue{
		IssueID:            issueID,
		OriginTable:        originTable,
		TargetTable:        targetTable,
		OriginColumns:      append([]string(nil), originColumns...),
		TargetColumns:      append([]string(nil), targetColumns...),
		IssueType:          issueType,
		Message:            message,
		AffectedRows:       affectedRows,
		AllowedResolutions: append([]string(nil), allowedResolutions...),
	}
	if len(originColumns) > 0 {
		issue.OriginColumn = originColumns[0]
	}
	if len(targetColumns) > 0 {
		issue.TargetColumn = targetColumns[0]
	}
	return issue
}

func buildValidationIssueID(
	issueType string,
	originTable string,
	targetTable string,
	originColumns []string,
	targetColumns []string,
) string {
	return strings.Join([]string{
		issueType,
		originTable,
		targetTable,
		strings.Join(originColumns, "|"),
		strings.Join(targetColumns, "|"),
	}, ":")
}

func allowedResolutionsForIssueType(issueType string) []string {
	switch issueType {
	case "null_not_null":
		return []string{
			entity.ValidationResolutionSkip,
			entity.ValidationResolutionDefault,
			entity.ValidationResolutionIgnore,
		}
	case "unique_violation":
		return []string{
			entity.ValidationResolutionSkip,
			entity.ValidationResolutionIgnore,
		}
	default:
		return []string{
			entity.ValidationResolutionSkip,
			entity.ValidationResolutionDefault,
			entity.ValidationResolutionNull,
			entity.ValidationResolutionIgnore,
		}
	}
}

func joinCols(cols []string) string {
	return strings.Join(cols, ", ")
}

func countMappedColumns(mappings []entity.TableMapping) int {
	total := 0
	for _, mapping := range mappings {
		total += len(mapping.ColumnMappings)
	}
	return total
}

func countMappedValueValidationRows(
	mappings []entity.TableMapping,
	originSchema *entity.SchemaInfo,
	draft entity.TargetSchemaDraft,
	enumLabels map[string]map[string]bool,
) int64 {
	draftTables := make(map[string]entity.TargetTableDraft, len(draft.Tables))
	for _, table := range draft.Tables {
		draftTables[table.Name] = table
	}

	var total int64
	for _, mapping := range mappings {
		targetTable, ok := draftTables[mapping.TargetTable]
		if !ok {
			continue
		}
		if len(buildMappedColumnValidationSpecs(mapping, targetTable, enumLabels)) == 0 {
			continue
		}
		total += tableRowCount(originSchema, mapping.OriginTable)
	}
	return total
}

func countRealFKValidationRows(
	mappings []entity.TableMapping,
	originSchema *entity.SchemaInfo,
	originPKs map[string][]string,
) int64 {
	mappingsByOrigin := make(map[string]entity.TableMapping, len(mappings))
	for _, mapping := range mappings {
		mappingsByOrigin[mapping.OriginTable] = mapping
	}

	var total int64
	for _, mapping := range mappings {
		originTable, ok := FindTable(originSchema, mapping.OriginTable)
		if !ok || len(originTable.ForeignKeys) == 0 {
			continue
		}
		if len(buildRealFKValidationSpecs(mapping, originTable.ForeignKeys, originPKs, mappingsByOrigin)) == 0 {
			continue
		}
		total += tableRowCount(originSchema, mapping.OriginTable)
	}
	return total
}

func countPseudoFKValidationRows(
	mappings []entity.TableMapping,
	originSchema *entity.SchemaInfo,
	draft entity.TargetSchemaDraft,
) int64 {
	if !draftHasPseudoForeignKeys(draft) {
		return 0
	}

	plan, err := migration.BuildPlan(mappings, originSchema, draft)
	if err != nil {
		return 0
	}

	var total int64
	for _, step := range plan.Steps {
		if len(step.PseudoForeignKeys) == 0 {
			continue
		}
		total += tableRowCount(originSchema, step.TableMapping.OriginTable)
	}
	return total
}

func countUniqueConstraintComparisons(
	mappings []entity.TableMapping,
	targetUCs map[string][]entity.UniqueConstraint,
) int {
	targetToMappings := make(map[string][]entity.TableMapping)
	for _, mapping := range mappings {
		targetToMappings[mapping.TargetTable] = append(targetToMappings[mapping.TargetTable], mapping)
	}

	total := 0
	for targetTable, tableMappings := range targetToMappings {
		if len(tableMappings) < 2 {
			continue
		}
		total += (len(tableMappings) * (len(tableMappings) - 1) / 2) * len(targetUCs[targetTable])
	}
	return total
}

func tableRowCount(schema *entity.SchemaInfo, tableName string) int64 {
	if schema == nil {
		return 0
	}
	table, ok := FindTable(schema, tableName)
	if !ok {
		return 0
	}
	return table.RowCount
}

// resolveOriginColumn finds which origin column maps to a given target column.
func resolveOriginColumn(m entity.TableMapping, targetCol string) string {
	for _, cm := range m.ColumnMappings {
		if cm.TargetColumn == targetCol {
			return cm.OriginColumn
		}
	}
	return ""
}

func (s *MigrationService) validationLog(level, table, message string) {
	s.validationStepLog(level, "", table, message)
}

func (s *MigrationService) validationStepLog(level, stepID, table, message string) {
	s.emitter.Emit("migration:log", entity.LogEntry{
		Timestamp: time.Now(),
		Level:     level,
		Table:     table,
		Row:       0,
		StepID:    stepID,
		Message:   message,
	})
}

func buildTargetColumnIndex(schema *entity.SchemaInfo) map[string]entity.ColumnInfo {
	index := make(map[string]entity.ColumnInfo)
	if schema == nil {
		return index
	}
	for _, t := range schema.Tables {
		for _, c := range t.Columns {
			index[t.Name+"."+c.Name] = c
		}
	}
	return index
}

func buildTargetUCIndex(schema *entity.SchemaInfo) map[string][]entity.UniqueConstraint {
	index := make(map[string][]entity.UniqueConstraint)
	if schema == nil {
		return index
	}
	for _, t := range schema.Tables {
		if len(t.UniqueConstraints) > 0 {
			index[t.Name] = t.UniqueConstraints
		}
	}
	return index
}

func isStringCategory(cat string) bool {
	return cat == "string" || cat == "text"
}

func isNumericCategory(cat string) bool {
	return cat == "int" || cat == "float" || cat == "bool"
}

func ApplyValidationResolutions(
	mappings []entity.TableMapping,
	issues []entity.ValidationIssue,
) []entity.TableMapping {
	// Handle unique_violation issues first (they reference combined table names)
	for _, issue := range issues {
		if issue.IssueType != "unique_violation" || issue.Resolution != "skip" {
			continue
		}
		// Mark all mappings that target this table to skip duplicate errors
		for i := range mappings {
			if mappings[i].TargetTable == issue.TargetTable {
				mappings[i].SkipDuplicateErrors = true
			}
		}
	}

	for i := range mappings {
		mappings[i].TupleResolutions = filterTupleResolutionsForActiveIssues(mappings[i].TupleResolutions, issues)
	}

	for _, issue := range issues {
		if issue.IssueType != "pseudo_fk_partial_tuple" && issue.IssueType != "fk_missing_reference" {
			continue
		}
		for i := range mappings {
			if mappings[i].OriginTable != issue.OriginTable || mappings[i].TargetTable != issue.TargetTable {
				continue
			}
			switch issue.Resolution {
			case entity.ValidationResolutionSkipRow, entity.ValidationResolutionNullTuple:
				mappings[i].TupleResolutions = upsertTupleResolution(mappings[i].TupleResolutions, entity.TupleResolutionRule{
					IssueID:       issue.IssueID,
					OriginColumns: append([]string(nil), issue.OriginColumns...),
					TargetColumns: append([]string(nil), issue.TargetColumns...),
					Resolution:    issue.Resolution,
				})
			case "", entity.ValidationResolutionIgnore:
				mappings[i].TupleResolutions = removeTupleResolution(mappings[i].TupleResolutions, issue.IssueID)
			}
		}
	}

	// Index remaining issues by origin table + column
	type issueKey struct{ table, column string }
	issueMap := make(map[issueKey]entity.ValidationIssue)
	for _, issue := range issues {
		if issue.Resolution == "" ||
			issue.Resolution == entity.ValidationResolutionIgnore ||
			issue.IssueType == "unique_violation" ||
			issue.IssueType == "pseudo_fk_partial_tuple" ||
			issue.IssueType == "pseudo_fk_missing_reference" {
			continue
		}
		originColumn := issue.OriginColumn
		if originColumn == "" && len(issue.OriginColumns) > 0 {
			originColumn = issue.OriginColumns[0]
		}
		issueMap[issueKey{issue.OriginTable, originColumn}] = issue
	}

	for i := range mappings {
		m := &mappings[i]
		for j := range m.ColumnMappings {
			cm := &m.ColumnMappings[j]
			issue, ok := issueMap[issueKey{m.OriginTable, cm.OriginColumn}]
			if !ok {
				continue
			}

			switch issue.Resolution {
			case "skip":
				m.SkipNullColumns = appendUnique(m.SkipNullColumns, cm.OriginColumn)

			case "default":
				cm.TransformsEnabled = true
				cm.TransformRules = append(cm.TransformRules, entity.TransformRule{
					MatchType:   "exact",
					OriginValue: "NULL",
					TargetValue: issue.DefaultValue,
				})
				if !cm.HasMismatch {
					cm.HasMismatch = true
				}

			case "null":
				cm.TransformsEnabled = true
				originValue := resolveOriginValue(issue.IssueType)
				cm.TransformRules = append(cm.TransformRules, entity.TransformRule{
					MatchType:   "exact",
					OriginValue: originValue,
					TargetValue: "NULL",
				})
				if !cm.HasMismatch {
					cm.HasMismatch = true
				}
			}
		}
	}

	return mappings
}

func resolveOriginValue(issueType string) string {
	switch issueType {
	case "zero_date":
		return "0000-00-00 00:00:00"
	case "empty_numeric":
		return ""
	default:
		return "NULL"
	}
}

func appendUnique(slice []string, val string) []string {
	for _, s := range slice {
		if s == val {
			return slice
		}
	}
	return append(slice, val)
}

func upsertTupleResolution(
	rules []entity.TupleResolutionRule,
	next entity.TupleResolutionRule,
) []entity.TupleResolutionRule {
	for index := range rules {
		if rules[index].IssueID == next.IssueID {
			rules[index] = next
			return rules
		}
	}
	return append(rules, next)
}

func removeTupleResolution(rules []entity.TupleResolutionRule, issueID string) []entity.TupleResolutionRule {
	if issueID == "" || len(rules) == 0 {
		return rules
	}
	filtered := rules[:0]
	for _, rule := range rules {
		if rule.IssueID == issueID {
			continue
		}
		filtered = append(filtered, rule)
	}
	return filtered
}

func filterTupleResolutionsForActiveIssues(
	rules []entity.TupleResolutionRule,
	issues []entity.ValidationIssue,
) []entity.TupleResolutionRule {
	if len(rules) == 0 {
		return nil
	}
	active := make(map[string]bool)
	for _, issue := range issues {
		if issue.IssueType != "pseudo_fk_partial_tuple" || issue.IssueID == "" {
			continue
		}
		active[issue.IssueID] = true
	}
	filtered := rules[:0]
	for _, rule := range rules {
		if active[rule.IssueID] {
			filtered = append(filtered, rule)
		}
	}
	return filtered
}

func (s *MigrationService) Cancel() {
	if s.engine != nil {
		s.engine.Cancel()
	}
}

func (s *MigrationService) validatePseudoFKAmbiguity(
	ctx context.Context,
	plan entity.MigrationPlan,
) error {
	mappingsByTarget := planMappingsByTargetOrigin(plan)

	seenPairs := make(map[string]bool)
	for _, step := range plan.Steps {
		for _, pseudo := range step.PseudoForeignKeys {
			lookups := pseudo.OriginLookups()
			if len(lookups) < 2 {
				continue
			}
			referencedMappings := mappingsByTarget[pseudo.ReferencedTargetTable]
			for i := 0; i < len(lookups); i++ {
				for j := i + 1; j < len(lookups); j++ {
					left := lookups[i]
					right := lookups[j]
					pairKey := pseudo.Name + ":" + pseudo.ReferencedTargetTable + ":" + left.OriginTable + ":" + right.OriginTable
					if seenPairs[pairKey] {
						continue
					}
					seenPairs[pairKey] = true

					leftMapping, leftOK := referencedMappings[left.OriginTable]
					rightMapping, rightOK := referencedMappings[right.OriginTable]
					if !leftOK || !rightOK {
						continue
					}
					leftColumns, leftOK := originColumnsForTargetColumns(leftMapping, pseudo.ReferencedTargetPK)
					rightColumns, rightOK := originColumnsForTargetColumns(rightMapping, pseudo.ReferencedTargetPK)
					if !leftOK || !rightOK || len(leftColumns) == 0 || len(leftColumns) != len(rightColumns) {
						continue
					}

					count, err := s.origin.CountDuplicatesAcrossTables(ctx, left.OriginTable, leftColumns, right.OriginTable, rightColumns)
					if err != nil {
						return fmt.Errorf(
							"validate pseudo foreign key %s on %s -> %s for ambiguous origin keys: %w",
							pseudo.Name,
							step.TableMapping.OriginTable,
							step.TableMapping.TargetTable,
							err,
						)
					}
					if count > 0 {
						return fmt.Errorf(
							"pseudo foreign key %s on target table %s is ambiguous: %d duplicate key tuples exist across origin tables %s and %s feeding referenced target %s",
							pseudo.Name,
							step.TableMapping.TargetTable,
							count,
							left.OriginTable,
							right.OriginTable,
							pseudo.ReferencedTargetTable,
						)
					}
				}
			}
		}
	}

	return nil
}

func planMappingsByTargetOrigin(plan entity.MigrationPlan) map[string]map[string]entity.TableMapping {
	index := make(map[string]map[string]entity.TableMapping)
	for _, step := range plan.Steps {
		targetMappings := index[step.TableMapping.TargetTable]
		if targetMappings == nil {
			targetMappings = make(map[string]entity.TableMapping)
			index[step.TableMapping.TargetTable] = targetMappings
		}
		targetMappings[step.TableMapping.OriginTable] = step.TableMapping
	}
	return index
}

func originColumnsForTargetColumns(mapping entity.TableMapping, targetColumns []string) ([]string, bool) {
	if len(targetColumns) == 0 {
		return nil, false
	}

	originColumns := make([]string, 0, len(targetColumns))
	for _, targetColumn := range targetColumns {
		matchCount := 0
		matchOrigin := ""
		for _, columnMapping := range mapping.ColumnMappings {
			if columnMapping.TargetColumn != targetColumn {
				continue
			}
			matchCount++
			matchOrigin = columnMapping.OriginColumn
		}
		if matchCount != 1 {
			return nil, false
		}
		originColumns = append(originColumns, matchOrigin)
	}
	return originColumns, true
}
