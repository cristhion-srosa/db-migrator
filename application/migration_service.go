package application

import (
	"context"
	"fmt"
	"strings"
	"time"

	"db-migrator/domain/entity"
	"db-migrator/domain/port"
	"db-migrator/domain/rule"
	"db-migrator/infrastructure/migration"
)

const (
	pseudoFKValidationBatchSize      = 10000
	pseudoFKValidationProgressStride = 50000
)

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
	draft entity.TargetSchemaDraft,
) (entity.MigrationPlan, error) {
	plan, err := migration.BuildPlan(mappings, originSchema, draft)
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

func (s *MigrationService) ValidateData(
	ctx context.Context,
	mappings []entity.TableMapping,
	originSchema *entity.SchemaInfo,
	targetSchema *entity.SchemaInfo,
	draft entity.TargetSchemaDraft,
) (*entity.ValidationResult, error) {
	targetDraftSchema := NewSchemaService().DraftToSchemaInfo(draft)
	targetColumns := buildTargetColumnIndex(targetDraftSchema)
	targetUCs := buildTargetUCIndex(targetDraftSchema)
	var issues []entity.ValidationIssue

	for _, m := range mappings {
		s.validationLog("info", m.OriginTable, fmt.Sprintf("Validating %s -> %s...", m.OriginTable, m.TargetTable))

		for _, cm := range m.ColumnMappings {
			tc, ok := targetColumns[m.TargetTable+"."+cm.TargetColumn]
			if !ok {
				continue
			}

			originCat := rule.NormalizeType(cm.OriginType)
			targetCat := rule.NormalizeType(cm.TargetType)

			// 1. NULL → NOT NULL
			if !tc.IsNullable && tc.DefaultValue == nil && !tc.IsPrimaryKey {
				count, err := s.origin.CountWhere(ctx, m.OriginTable,
					fmt.Sprintf("%s IS NULL", cm.OriginColumn))
				if err != nil {
					return nil, fmt.Errorf("validate %s.%s: %w", m.OriginTable, cm.OriginColumn, err)
				}
				if count > 0 {
					s.validationLog("warn", m.OriginTable,
						fmt.Sprintf("Found %d rows with NULL in %s (target NOT NULL)", count, cm.OriginColumn))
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
				}
			}

			// 2. Zero dates (MySQL → PostgreSQL)
			if originCat == "date" {
				cond := fmt.Sprintf("%s = '0000-00-00' OR %s = '0000-00-00 00:00:00'",
					cm.OriginColumn, cm.OriginColumn)
				count, err := s.origin.CountWhere(ctx, m.OriginTable, cond)
				if err != nil {
					count = 0
				}
				if count > 0 {
					s.validationLog("warn", m.OriginTable,
						fmt.Sprintf("Found %d rows with zero date in %s", count, cm.OriginColumn))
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
				}
			}

			// 3. Empty string → numeric
			if isStringCategory(originCat) && isNumericCategory(targetCat) {
				count, err := s.origin.CountWhere(ctx, m.OriginTable,
					fmt.Sprintf("%s = ''", cm.OriginColumn))
				if err != nil {
					return nil, fmt.Errorf("validate %s.%s: %w", m.OriginTable, cm.OriginColumn, err)
				}
				if count > 0 {
					s.validationLog("warn", m.OriginTable,
						fmt.Sprintf("Found %d rows with empty string in %s (numeric target)", count, cm.OriginColumn))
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
				}
			}

			// 4. Type mismatch without transform rules
			if cm.HasMismatch && len(cm.TransformRules) == 0 {
				rowCount, err := s.origin.GetRowCount(ctx, m.OriginTable)
				if err != nil {
					rowCount = 0
				}
				if rowCount > 0 {
					s.validationLog("warn", m.OriginTable,
						fmt.Sprintf("Type mismatch on %s without transform rules (%d rows)", cm.OriginColumn, rowCount))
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
				}
			}
		}
	}

	// 5. Unique constraint violations for shared targets
	ucIssues := s.validateUniqueConstraints(ctx, mappings, targetUCs)
	issues = append(issues, ucIssues...)

	pseudoIssues, err := s.validatePseudoForeignKeys(ctx, mappings, originSchema, targetSchema, draft)
	if err != nil {
		return nil, err
	}
	issues = append(issues, pseudoIssues...)

	if len(issues) == 0 {
		s.validationLog("info", "", "Validation complete: no issues found")
	} else {
		s.validationLog("info", "", fmt.Sprintf("Validation complete: %d issues found", len(issues)))
	}

	return &entity.ValidationResult{Issues: issues}, nil
}

func (s *MigrationService) validateUniqueConstraints(
	ctx context.Context,
	mappings []entity.TableMapping,
	targetUCs map[string][]entity.UniqueConstraint,
) []entity.ValidationIssue {
	var issues []entity.ValidationIssue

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
			s.validationLog("info", targetTable,
				fmt.Sprintf("Shared target %s (origins: %s) has no unique constraints", targetTable, joinCols(origins)))
			continue
		}

		ucNames := make([]string, len(ucs))
		for k, uc := range ucs {
			ucNames[k] = fmt.Sprintf("%s(%s)", uc.ConstraintName, joinCols(uc.Columns))
		}
		s.validationLog("info", targetTable,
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
							s.validationLog("warn", targetTable,
								fmt.Sprintf("Cannot resolve target column %s for constraint %s: %s->%q, %s->%q",
									targetCol, uc.ConstraintName, m1.OriginTable, oc1, m2.OriginTable, oc2))
							allResolved = false
							break
						}
						originCols1 = append(originCols1, oc1)
						originCols2 = append(originCols2, oc2)
					}

					if !allResolved {
						continue
					}

					count, err := s.origin.CountDuplicatesAcrossTables(
						ctx, m1.OriginTable, originCols1, m2.OriginTable, originCols2)
					if err != nil {
						s.validationLog("warn", targetTable,
							fmt.Sprintf("Failed to check duplicates for %s: %v", uc.ConstraintName, err))
						continue
					}

					if count > 0 {
						originLabel := fmt.Sprintf("%s(%s) / %s(%s)",
							m1.OriginTable, joinCols(originCols1),
							m2.OriginTable, joinCols(originCols2))
						targetLabel := joinCols(uc.Columns)
						s.validationLog("warn", targetTable,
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
				}
			}
		}
	}

	return issues
}

func (s *MigrationService) validatePseudoForeignKeys(
	ctx context.Context,
	mappings []entity.TableMapping,
	originSchema *entity.SchemaInfo,
	targetSchema *entity.SchemaInfo,
	draft entity.TargetSchemaDraft,
) ([]entity.ValidationIssue, error) {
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
				s.validationLog("info", step.TableMapping.TargetTable,
					fmt.Sprintf("Loading pseudo foreign key reference keys from origin %s for %s...", originTable, pseudo.Name))
				cache, err := loadTupleTokenSet(ctx, s.origin, originTable, pkColumns, pseudoFKValidationBatchSize)
				if err != nil {
					return nil, fmt.Errorf("validate pseudo foreign key %s on %s: load origin keys from %s: %w", pseudo.Name, step.TableMapping.TargetTable, originTable, err)
				}
				originTupleCaches[originTable] = cache
				s.validationLog("info", step.TableMapping.TargetTable,
					fmt.Sprintf("Loaded %d pseudo foreign key reference keys from origin %s for %s", len(cache), originTable, pseudo.Name))
			}
			if _, ok := targetTupleCaches[pseudo.ReferencedTargetTable]; ok {
				continue
			}
			liveTableName, ok := liveTargetTables[pseudo.ReferencedTargetTable]
			if !ok {
				targetTupleCaches[pseudo.ReferencedTargetTable] = map[string]bool{}
				s.validationLog("info", step.TableMapping.TargetTable,
					fmt.Sprintf("Skipping live target fallback scan for pseudo foreign key %s because %s does not exist yet", pseudo.Name, pseudo.ReferencedTargetTable))
				continue
			}
			s.validationLog("info", step.TableMapping.TargetTable,
				fmt.Sprintf("Loading live target keys from %s for pseudo foreign key %s...", liveTableName, pseudo.Name))
			cache, err := loadTupleTokenSet(ctx, s.target, liveTableName, pseudo.ReferencedTargetPK, pseudoFKValidationBatchSize)
			if err != nil {
				return nil, fmt.Errorf("validate pseudo foreign key %s on %s: load target keys from %s: %w", pseudo.Name, step.TableMapping.TargetTable, liveTableName, err)
			}
			targetTupleCaches[pseudo.ReferencedTargetTable] = cache
			s.validationLog("info", step.TableMapping.TargetTable,
				fmt.Sprintf("Loaded %d live target keys from %s for pseudo foreign key %s", len(cache), liveTableName, pseudo.Name))
		}
	}

	var issues []entity.ValidationIssue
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
		s.validationLog("info", mapping.OriginTable,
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
			for scannedRows >= nextProgressLog {
				s.validationLog("info", mapping.OriginTable,
					fmt.Sprintf("Validated %d rows for pseudo foreign keys on %s -> %s", scannedRows, mapping.OriginTable, mapping.TargetTable))
				nextProgressLog += pseudoFKValidationProgressStride
			}

			if useKeysetPagination {
				afterCursor = cursorValuesFromFetchedRow(rows[len(rows)-1], pkColumns)
			} else {
				offset += pseudoFKValidationBatchSize
			}
		}
		s.validationLog("info", mapping.OriginTable,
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
		if columnMapping.HasMismatch && len(columnMapping.TransformRules) > 0 {
			transformed, err := rule.ApplyRules(value, columnMapping.TransformRules, columnMapping.TargetType)
			if err != nil {
				return nil, pseudoTupleAllNull, fmt.Errorf("column %s: %w", columnMapping.OriginColumn, err)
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
	s.emitter.Emit("migration:log", entity.LogEntry{
		Timestamp: time.Now(),
		Level:     level,
		Table:     table,
		Row:       0,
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
		if issue.IssueType != "pseudo_fk_partial_tuple" {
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
				cm.TransformRules = append(cm.TransformRules, entity.TransformRule{
					MatchType:   "exact",
					OriginValue: "NULL",
					TargetValue: issue.DefaultValue,
				})
				if !cm.HasMismatch {
					cm.HasMismatch = true
				}

			case "null":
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
