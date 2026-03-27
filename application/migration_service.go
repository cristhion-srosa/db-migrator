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
	mappings []entity.TableMapping,
	originSchema *entity.SchemaInfo,
) entity.MigrationPlan {
	return migration.BuildPlan(mappings, originSchema)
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
	originSchema, targetSchema *entity.SchemaInfo,
) (*entity.ValidationResult, error) {
	targetColumns := buildTargetColumnIndex(targetSchema)
	targetUCs := buildTargetUCIndex(targetSchema)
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
					issues = append(issues, entity.ValidationIssue{
						OriginTable:  m.OriginTable,
						TargetTable:  m.TargetTable,
						OriginColumn: cm.OriginColumn,
						TargetColumn: cm.TargetColumn,
						IssueType:    "null_not_null",
						AffectedRows: count,
					})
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
					issues = append(issues, entity.ValidationIssue{
						OriginTable:  m.OriginTable,
						TargetTable:  m.TargetTable,
						OriginColumn: cm.OriginColumn,
						TargetColumn: cm.TargetColumn,
						IssueType:    "zero_date",
						AffectedRows: count,
					})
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
					issues = append(issues, entity.ValidationIssue{
						OriginTable:  m.OriginTable,
						TargetTable:  m.TargetTable,
						OriginColumn: cm.OriginColumn,
						TargetColumn: cm.TargetColumn,
						IssueType:    "empty_numeric",
						AffectedRows: count,
					})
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
					issues = append(issues, entity.ValidationIssue{
						OriginTable:  m.OriginTable,
						TargetTable:  m.TargetTable,
						OriginColumn: cm.OriginColumn,
						TargetColumn: cm.TargetColumn,
						IssueType:    "type_mismatch",
						AffectedRows: rowCount,
					})
				}
			}
		}
	}

	// 5. Unique constraint violations for shared targets
	ucIssues := s.validateUniqueConstraints(ctx, mappings, targetUCs)
	issues = append(issues, ucIssues...)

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
						issues = append(issues, entity.ValidationIssue{
							OriginTable:  m1.OriginTable + " + " + m2.OriginTable,
							TargetTable:  targetTable,
							OriginColumn: joinCols(originCols1) + " / " + joinCols(originCols2),
							TargetColumn: targetLabel,
							IssueType:    "unique_violation",
							AffectedRows: count,
						})
					}
				}
			}
		}
	}

	return issues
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

	// Index remaining issues by origin table + column
	type issueKey struct{ table, column string }
	issueMap := make(map[issueKey]entity.ValidationIssue)
	for _, issue := range issues {
		if issue.Resolution == "" || issue.Resolution == "ignore" || issue.IssueType == "unique_violation" {
			continue
		}
		issueMap[issueKey{issue.OriginTable, issue.OriginColumn}] = issue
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

func (s *MigrationService) Cancel() {
	if s.engine != nil {
		s.engine.Cancel()
	}
}
