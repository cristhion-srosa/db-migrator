package application

import (
	"context"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"db-migrator/domain/entity"
)

var (
	triggerRowReferencePattern = regexp.MustCompile("(?i)\\b(?:NEW|OLD)\\s*\\.\\s*[`\"]?([a-zA-Z_][a-zA-Z0-9_$]*)[`\"]?")
)

func (s *MigrationService) ReviewTriggers(
	ctx context.Context,
	triggers []entity.TriggerMigration,
	mappings []entity.TableMapping,
	originSchema *entity.SchemaInfo,
	targetSchema *entity.SchemaInfo,
	draft entity.TargetSchemaDraft,
) (entity.TriggerReviewResult, error) {
	if originSchema == nil {
		return entity.TriggerReviewResult{}, fmt.Errorf("origin schema is required for trigger review")
	}

	mappingByOrigin := make(map[string]entity.TableMapping, len(mappings))
	duplicateOriginMappings := make(map[string]bool)
	targetOriginCounts := make(map[string]int)
	for _, mapping := range mappings {
		if _, exists := mappingByOrigin[mapping.OriginTable]; exists {
			duplicateOriginMappings[mapping.OriginTable] = true
		} else {
			mappingByOrigin[mapping.OriginTable] = mapping
		}
		targetOriginCounts[mapping.TargetTable]++
	}

	draftTables := make(map[string]entity.TargetTableDraft, len(draft.Tables))
	for _, table := range draft.Tables {
		draftTables[table.Name] = table
	}

	liveTargetTables := make(map[string]entity.TableInfo)
	if targetSchema != nil {
		for _, table := range targetSchema.Tables {
			liveTargetTables[table.Name] = table
		}
	}

	mappedOriginTables := make(map[string]string, len(mappings))
	for _, mapping := range mappings {
		mappedOriginTables[mapping.OriginTable] = mapping.TargetTable
	}

	reviews := make([]entity.TriggerReview, 0, len(triggers))
	reviewIndexByID := make(map[string]int, len(triggers))

	for _, trigger := range triggers {
		review := entity.TriggerReview{
			TriggerID:   trigger.ID,
			Name:        trigger.Name,
			OriginTable: trigger.OriginTable,
			Keep:        trigger.Keep,
			Compatible:  !trigger.Keep,
			ProofStatus: entity.TriggerProofSkipped,
		}
		reviews = append(reviews, review)
		reviewIndexByID[trigger.ID] = len(reviews) - 1
	}

	for index, trigger := range triggers {
		review := &reviews[index]
		if !trigger.Keep {
			review.ProofMessage = "Trigger excluded from migration."
			continue
		}

		sqlText := effectiveTriggerSQL(trigger)
		if sqlText == "" {
			addTriggerReviewIssue(review, "missing_sql", "error", "Trigger SQL is empty. Add SQL or exclude this trigger.")
			finalizeTriggerReview(review)
			continue
		}

		mapping, hasMapping := mappingByOrigin[trigger.OriginTable]
		if duplicateOriginMappings[trigger.OriginTable] {
			addTriggerReviewIssue(review, "duplicate_origin_mapping", "error", fmt.Sprintf("Origin table %s maps to multiple target tables, so this trigger has no unambiguous target.", trigger.OriginTable))
		}
		if !hasMapping {
			addTriggerReviewIssue(review, "unmapped_origin_table", "error", fmt.Sprintf("Origin table %s is not mapped to a target table, so its trigger cannot be migrated.", trigger.OriginTable))
			finalizeTriggerReview(review)
			continue
		}

		review.TargetTable = mapping.TargetTable
		draftTable, draftExists := draftTables[mapping.TargetTable]
		if !draftExists {
			addTriggerReviewIssue(review, "missing_target_table", "error", fmt.Sprintf("Target table %s does not exist in the draft schema.", mapping.TargetTable))
		}
		if targetOriginCounts[mapping.TargetTable] > 1 {
			addTriggerReviewIssue(review, "shared_target_table", "error", fmt.Sprintf("Target table %s receives rows from multiple origin tables, so attaching this trigger there would change when it fires.", mapping.TargetTable))
		}

		s.reviewTriggerDialectCompatibility(review, trigger, sqlText, draftExists)
		if draftExists {
			s.reviewTriggerDependencies(review, trigger, sqlText, mapping, draftTable, originSchema, mappings, mappedOriginTables)
		}

		if review.Blocking {
			review.ProofMessage = "Skipped target proof because blocking compatibility issues remain."
			finalizeTriggerReview(review)
			continue
		}

		switch strings.ToLower(strings.TrimSpace(s.target.Driver())) {
		case "postgres":
			if _, exists := liveTargetTables[mapping.TargetTable]; !exists {
				review.ProofMessage = fmt.Sprintf("Skipped target proof because live target table %s does not exist yet.", mapping.TargetTable)
			} else if err := s.proveTriggerSQL(ctx, sqlText); err != nil {
				review.ProofStatus = entity.TriggerProofFailed
				review.ProofMessage = fmt.Sprintf("Target proof failed: %v", err)
				addTriggerReviewIssue(review, "target_proof_failed", "error", fmt.Sprintf("Target PostgreSQL rejected this trigger SQL: %v", err))
			} else {
				review.ProofStatus = entity.TriggerProofPassed
				review.ProofMessage = "Target PostgreSQL accepted the trigger SQL inside a rolled-back proof transaction."
			}
		default:
			review.ProofMessage = "Safe target proof is currently available only for PostgreSQL targets."
		}

		finalizeTriggerReview(review)
	}

	s.applyTriggerOrderingChecks(triggers, reviews, reviewIndexByID)

	for index := range reviews {
		finalizeTriggerReview(&reviews[index])
	}

	return entity.TriggerReviewResult{Reviews: reviews}, nil
}

func (s *MigrationService) reviewTriggerDialectCompatibility(
	review *entity.TriggerReview,
	trigger entity.TriggerMigration,
	sqlText string,
	targetDraftExists bool,
) {
	lowerSQL := strings.ToLower(sqlText)
	targetDriver := strings.ToLower(strings.TrimSpace(s.target.Driver()))
	originDriver := strings.ToLower(strings.TrimSpace(s.origin.Driver()))

	if strings.EqualFold(trigger.Timing, "INSTEAD OF") && targetDraftExists {
		addTriggerReviewIssue(review, "instead_of_base_table", "error", fmt.Sprintf("INSTEAD OF trigger %s targets a regular table. This app migrates tables, not views.", trigger.Name))
	}

	switch targetDriver {
	case "mysql":
		if !strings.EqualFold(trigger.Level, "ROW") {
			addTriggerReviewIssue(review, "mysql_statement_level_unsupported", "error", "MySQL supports only row-level triggers. Rewrite this trigger or exclude it.")
		}
		if strings.EqualFold(trigger.Timing, "INSTEAD OF") {
			addTriggerReviewIssue(review, "mysql_instead_of_unsupported", "error", "MySQL does not support INSTEAD OF triggers.")
		}
		if containsTriggerEvent(trigger.Events, "TRUNCATE") {
			addTriggerReviewIssue(review, "mysql_truncate_unsupported", "error", "MySQL does not support TRUNCATE triggers.")
		}
		if len(trigger.Events) > 1 {
			addTriggerReviewIssue(review, "mysql_multi_event_unsupported", "error", "MySQL requires separate triggers per event. Split this trigger or exclude it.")
		}
		if strings.Contains(lowerSQL, " when ") || strings.Contains(lowerSQL, "\nwhen ") || strings.Contains(lowerSQL, "\twhen ") {
			addTriggerReviewIssue(review, "mysql_when_clause_unsupported", "error", "MySQL does not support WHEN clauses on triggers.")
		}
		if strings.Contains(lowerSQL, "for each statement") {
			addTriggerReviewIssue(review, "mysql_statement_clause_unsupported", "error", "MySQL does not support statement-level triggers.")
		}
		if strings.Contains(lowerSQL, "execute function") || strings.Contains(lowerSQL, "execute procedure") {
			addTriggerReviewIssue(review, "mysql_postgres_sql_detected", "error", "The SQL still uses PostgreSQL EXECUTE FUNCTION syntax. Rewrite it for MySQL.")
		}
	case "postgres":
		if originDriver == "mysql" && normalizeSQLForComparison(sqlText) == normalizeSQLForComparison(trigger.SourceSQL) {
			addTriggerReviewIssue(review, "postgres_mysql_source_sql", "error", "This is still the original MySQL trigger SQL. Rewrite it as PostgreSQL function + trigger DDL.")
		}
		if strings.Contains(lowerSQL, "definer=") {
			addTriggerReviewIssue(review, "postgres_definer_ignored", "warning", "PostgreSQL does not support MySQL DEFINER trigger syntax. Remove or replace it.")
		}
		if originDriver == "mysql" && !strings.Contains(lowerSQL, "execute function") && !strings.Contains(lowerSQL, "execute procedure") {
			addTriggerReviewIssue(review, "postgres_missing_execute_function", "error", "PostgreSQL CREATE TRIGGER statements must call EXECUTE FUNCTION or EXECUTE PROCEDURE.")
		}
		if trigger.FunctionName != "" && !strings.Contains(lowerSQL, "create function") && !strings.Contains(lowerSQL, "create or replace function") {
			addTriggerReviewIssue(review, "missing_function_ddl", "warning", fmt.Sprintf("The SQL does not define trigger function %s. This only works if that function already exists on the target.", trigger.FunctionName))
		}
	}
}

func (s *MigrationService) reviewTriggerDependencies(
	review *entity.TriggerReview,
	trigger entity.TriggerMigration,
	sqlText string,
	mapping entity.TableMapping,
	draftTable entity.TargetTableDraft,
	originSchema *entity.SchemaInfo,
	mappings []entity.TableMapping,
	mappedOriginTables map[string]string,
) {
	if mapping.TargetTable != "" && mapping.TargetTable != trigger.OriginTable && sqlUsesTriggerOnTable(sqlText, trigger.OriginTable) {
		addTriggerReviewIssue(review, "stale_on_table_reference", "error", fmt.Sprintf("The trigger SQL still binds to origin table %s instead of target table %s.", trigger.OriginTable, mapping.TargetTable))
	}

	targetColumns := make(map[string]bool, len(draftTable.Columns))
	targetColumnsByOrigin := make(map[string]string, len(mapping.ColumnMappings))
	for _, column := range draftTable.Columns {
		targetColumns[strings.ToLower(column.Name)] = true
	}
	for _, columnMapping := range mapping.ColumnMappings {
		targetColumnsByOrigin[strings.ToLower(columnMapping.OriginColumn)] = columnMapping.TargetColumn
	}

	seenRowRefs := make(map[string]bool)
	for _, match := range triggerRowReferencePattern.FindAllStringSubmatch(sqlText, -1) {
		if len(match) < 2 {
			continue
		}
		originColumn := strings.TrimSpace(match[1])
		if originColumn == "" {
			continue
		}
		originKey := strings.ToLower(originColumn)
		if seenRowRefs[originKey] {
			continue
		}
		seenRowRefs[originKey] = true

		if targetColumn, mapped := targetColumnsByOrigin[originKey]; mapped {
			if !strings.EqualFold(targetColumn, originColumn) {
				addTriggerReviewIssue(review, "stale_column_reference", "error", fmt.Sprintf("The trigger SQL still references column %s, but the mapped target column is %s.", originColumn, targetColumn))
			}
			continue
		}

		if !targetColumns[originKey] {
			addTriggerReviewIssue(review, "missing_target_column", "error", fmt.Sprintf("The trigger SQL references column %s, but target table %s does not have that column.", originColumn, mapping.TargetTable))
		}
	}

	for _, otherMapping := range mappings {
		if otherMapping.OriginTable == trigger.OriginTable {
			continue
		}
		if otherMapping.OriginTable == otherMapping.TargetTable {
			continue
		}
		if sqlReferencesTableDML(sqlText, otherMapping.OriginTable) {
			addTriggerReviewIssue(review, "stale_dependent_table_reference", "error", fmt.Sprintf("The trigger SQL still references origin table %s, which maps to target table %s.", otherMapping.OriginTable, otherMapping.TargetTable))
		}
	}

	for _, table := range originSchema.Tables {
		if table.Name == trigger.OriginTable {
			continue
		}
		if _, mapped := mappedOriginTables[table.Name]; mapped {
			continue
		}
		if sqlReferencesTableDML(sqlText, table.Name) {
			addTriggerReviewIssue(review, "unmapped_dependent_table", "error", fmt.Sprintf("The trigger SQL references origin table %s, but that table is not mapped into the target.", table.Name))
		}
	}
}

func (s *MigrationService) applyTriggerOrderingChecks(
	triggers []entity.TriggerMigration,
	reviews []entity.TriggerReview,
	reviewIndexByID map[string]int,
) {
	targetDriver := strings.ToLower(strings.TrimSpace(s.target.Driver()))
	if targetDriver != "mysql" && targetDriver != "postgres" {
		return
	}

	groups := make(map[string][]entity.TriggerMigration)
	for _, trigger := range triggers {
		if !trigger.Keep {
			continue
		}
		reviewIndex, ok := reviewIndexByID[trigger.ID]
		if !ok {
			continue
		}
		targetTable := reviews[reviewIndex].TargetTable
		if targetTable == "" {
			continue
		}
		groups[triggerOrderingKey(trigger, targetTable)] = append(groups[triggerOrderingKey(trigger, targetTable)], trigger)
	}

	for _, group := range groups {
		if len(group) < 2 || !groupUsesActionOrder(group) {
			continue
		}

		switch targetDriver {
		case "mysql":
			for _, trigger := range group {
				index, ok := reviewIndexByID[trigger.ID]
				if !ok {
					continue
				}
				if sqlDefinesMySQLTriggerOrder(effectiveTriggerSQL(trigger)) {
					continue
				}
				addTriggerReviewIssue(&reviews[index], "missing_mysql_trigger_order", "error", "Multiple kept MySQL triggers share the same table/timing/event, but the SQL does not preserve ACTION_ORDER with FOLLOWS/PRECEDES.")
			}
		case "postgres":
			for _, trigger := range group {
				index, ok := reviewIndexByID[trigger.ID]
				if !ok {
					continue
				}
				addTriggerReviewIssue(&reviews[index], "postgres_trigger_ordering_mismatch", "error", "Multiple kept triggers rely on MySQL ACTION_ORDER semantics, which PostgreSQL does not preserve.")
			}
		}
	}
}

func (s *MigrationService) proveTriggerSQL(ctx context.Context, sqlText string) error {
	if err := s.target.BeginTx(ctx); err != nil {
		return fmt.Errorf("begin proof transaction: %w", err)
	}

	applyErr := s.target.ApplySchemaPlan(ctx, entity.SchemaChangePlan{
		ForwardSQL: []string{sqlText},
	})
	rollbackErr := s.target.RollbackTx(ctx)
	if applyErr != nil {
		if rollbackErr != nil {
			return fmt.Errorf("%w (rollback failed: %v)", applyErr, rollbackErr)
		}
		return applyErr
	}
	if rollbackErr != nil {
		return fmt.Errorf("rollback proof transaction: %w", rollbackErr)
	}
	return nil
}

func effectiveTriggerSQL(trigger entity.TriggerMigration) string {
	if sqlText := strings.TrimSpace(trigger.SQL); sqlText != "" {
		return sqlText
	}
	return strings.TrimSpace(trigger.SourceSQL)
}

func normalizeSQLForComparison(sqlText string) string {
	fields := strings.Fields(strings.ToLower(strings.TrimSpace(sqlText)))
	return strings.Join(fields, " ")
}

func containsTriggerEvent(events []string, needle string) bool {
	for _, eventName := range events {
		if strings.EqualFold(strings.TrimSpace(eventName), needle) {
			return true
		}
	}
	return false
}

func sqlUsesTriggerOnTable(sqlText, tableName string) bool {
	if strings.TrimSpace(tableName) == "" {
		return false
	}
	pattern := regexp.MustCompile(fmt.Sprintf(`(?i)\bON\s+["`+"`"+`]?%s["`+"`"+`]?\b`, regexp.QuoteMeta(tableName)))
	return pattern.MatchString(sqlText)
}

func sqlReferencesTableDML(sqlText, tableName string) bool {
	if strings.TrimSpace(tableName) == "" {
		return false
	}
	pattern := regexp.MustCompile(fmt.Sprintf(`(?i)(?:\bFROM\b|\bJOIN\b|\bUPDATE\b|\bINTO\b|\bDELETE\s+FROM\b)\s+["`+"`"+`]?%s["`+"`"+`]?\b`, regexp.QuoteMeta(tableName)))
	return pattern.MatchString(sqlText)
}

func triggerOrderingKey(trigger entity.TriggerMigration, targetTable string) string {
	events := append([]string(nil), trigger.Events...)
	for index := range events {
		events[index] = strings.ToUpper(strings.TrimSpace(events[index]))
	}
	sort.Strings(events)
	return strings.ToLower(strings.TrimSpace(targetTable)) + "|" + strings.ToUpper(strings.TrimSpace(trigger.Timing)) + "|" + strings.Join(events, ",")
}

func groupUsesActionOrder(group []entity.TriggerMigration) bool {
	for _, trigger := range group {
		if trigger.ActionOrder != nil {
			return true
		}
	}
	return false
}

func sqlDefinesMySQLTriggerOrder(sqlText string) bool {
	lowerSQL := strings.ToLower(sqlText)
	return strings.Contains(lowerSQL, " follows ") || strings.Contains(lowerSQL, " precedes ")
}

func addTriggerReviewIssue(review *entity.TriggerReview, code, severity, message string) {
	for _, issue := range review.Issues {
		if issue.Code == code && issue.Message == message {
			return
		}
	}
	review.Issues = append(review.Issues, entity.TriggerReviewIssue{
		Code:     code,
		Severity: severity,
		Message:  message,
	})
	if severity == "error" {
		review.Blocking = true
	}
}

func finalizeTriggerReview(review *entity.TriggerReview) {
	sort.SliceStable(review.Issues, func(i, j int) bool {
		left := review.Issues[i]
		right := review.Issues[j]
		if triggerIssueSeverityRank(left.Severity) != triggerIssueSeverityRank(right.Severity) {
			return triggerIssueSeverityRank(left.Severity) < triggerIssueSeverityRank(right.Severity)
		}
		if left.Code != right.Code {
			return left.Code < right.Code
		}
		return left.Message < right.Message
	})
	review.Compatible = !review.Blocking
}

func triggerIssueSeverityRank(severity string) int {
	switch strings.ToLower(strings.TrimSpace(severity)) {
	case "error":
		return 0
	case "warning":
		return 1
	default:
		return 2
	}
}
