package migration

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"db-migrator/domain/entity"
	"db-migrator/domain/port"
	"db-migrator/domain/rule"
	"github.com/google/uuid"
)

const (
	defaultFetchBatchSize  = 10000
	defaultInsertBatchSize = 500
)

type Engine struct {
	origin   port.DatabasePort
	target   port.DatabasePort
	tracker  port.IDTrackerPort
	emitter  port.EventEmitterPort
	cancelFn context.CancelFunc
	// FK definitions from origin schema, keyed by table name
	originFKs map[string][]entity.FKInfo
	// PK columns from origin schema, keyed by table name
	originPKs map[string][]string
	// PK columns from target schema, keyed by table name
	targetPKs map[string][]string
	// Target table definitions, keyed by table name.
	targetTables map[string]entity.TableInfo
	// Per-column generation strategy keyed by "table.column".
	columnGeneration map[string]string
	// Maps origin table name -> target table name for FK resolution
	originToTarget map[string]string
	// Target tables that receive rows from multiple origin tables
	sharedTargets map[string]bool
	// Whether to wrap the entire migration in a single transaction
	wrapInTransaction bool
	// Configurable batch sizes
	fetchBatchSize    int
	insertBatchSize   int
	preserveOriginIDs bool
	// Cached live target PK tuples for pseudo-FK fallback checks.
	targetPKTupleCache map[string]map[string]bool
}

type fkRewriteSpec struct {
	referencedOriginTable string
	originColumns         []string
	targetColumns         []string
	issueID               string
}

func NewEngine(
	origin port.DatabasePort,
	target port.DatabasePort,
	tracker port.IDTrackerPort,
	emitter port.EventEmitterPort,
) *Engine {
	return &Engine{
		origin:             origin,
		target:             target,
		tracker:            tracker,
		emitter:            emitter,
		originFKs:          make(map[string][]entity.FKInfo),
		originPKs:          make(map[string][]string),
		targetPKs:          make(map[string][]string),
		targetTables:       make(map[string]entity.TableInfo),
		columnGeneration:   make(map[string]string),
		originToTarget:     make(map[string]string),
		fetchBatchSize:     defaultFetchBatchSize,
		insertBatchSize:    defaultInsertBatchSize,
		targetPKTupleCache: make(map[string]map[string]bool),
	}
}

func (e *Engine) Execute(ctx context.Context, plan entity.MigrationPlan) error {
	ctx, cancel := context.WithCancel(ctx)
	e.cancelFn = cancel
	defer cancel()

	// Build lookup maps for FK resolution and detect shared targets
	targetOriginCount := make(map[string]int)
	for _, step := range plan.Steps {
		e.originToTarget[step.TableMapping.OriginTable] = step.TableMapping.TargetTable
		targetOriginCount[step.TableMapping.TargetTable]++
	}
	e.sharedTargets = make(map[string]bool)
	for target, count := range targetOriginCount {
		if count > 1 {
			e.sharedTargets[target] = true
		}
	}
	e.targetPKTupleCache = make(map[string]map[string]bool)

	if err := e.preparePseudoFKTargetCaches(ctx, plan); err != nil {
		return err
	}

	if e.wrapInTransaction {
		if err := e.target.BeginTx(ctx); err != nil {
			return fmt.Errorf("failed to begin transaction: %w", err)
		}
	}

	if err := e.target.DisableFKChecks(ctx); err != nil {
		if e.wrapInTransaction {
			e.target.RollbackTx(ctx)
			e.log("info", "", 0, "Transaction rolled back, target database unchanged")
		}
		return fmt.Errorf("failed to disable FK checks: %w", err)
	}

	for _, step := range plan.Steps {
		if err := ctx.Err(); err != nil {
			if e.wrapInTransaction {
				e.log("info", "", 0, "Migration cancelled, rolling back transaction...")
				e.target.RollbackTx(ctx)
				e.log("info", "", 0, "Transaction rolled back, target database unchanged")
			}
			return err
		}

		if err := e.executeStep(ctx, step, plan); err != nil {
			e.target.EnableFKChecks(ctx)
			if e.wrapInTransaction {
				e.log("info", "", 0, "Migration failed, rolling back transaction...")
				e.target.RollbackTx(ctx)
				e.log("info", "", 0, "Transaction rolled back, target database unchanged")
			}
			return err
		}
	}

	if err := e.target.EnableFKChecks(ctx); err != nil {
		if e.wrapInTransaction {
			e.target.RollbackTx(ctx)
		}
		return fmt.Errorf("failed to re-enable FK checks: %w", err)
	}

	if e.wrapInTransaction {
		if err := e.target.CommitTx(ctx); err != nil {
			return fmt.Errorf("failed to commit transaction: %w", err)
		}
	}

	e.emitter.Emit("migration:complete", nil)
	return nil
}

func (e *Engine) preparePseudoFKTargetCaches(ctx context.Context, plan entity.MigrationPlan) error {
	required := make(map[string][]string)
	for _, step := range plan.Steps {
		for _, pseudo := range step.PseudoForeignKeys {
			if len(pseudo.ReferencedTargetPK) == 0 {
				continue
			}
			if _, ok := required[pseudo.ReferencedTargetTable]; ok {
				continue
			}
			required[pseudo.ReferencedTargetTable] = append([]string(nil), pseudo.ReferencedTargetPK...)
		}
	}

	for tableName, pkColumns := range required {
		if err := e.loadTargetPKTupleCache(ctx, tableName, pkColumns); err != nil {
			return fmt.Errorf("load existing target keys for pseudo foreign keys on %s: %w", tableName, err)
		}
	}
	return nil
}

func (e *Engine) loadTargetPKTupleCache(ctx context.Context, tableName string, pkColumns []string) error {
	if len(pkColumns) == 0 {
		return nil
	}
	if _, ok := e.targetPKTupleCache[tableName]; ok {
		return nil
	}

	cache := make(map[string]bool)
	var afterCursor []interface{}
	for {
		req := port.FetchRowsRequest{
			Columns: append([]string(nil), pkColumns...),
			OrderBy: append([]string(nil), pkColumns...),
			Limit:   e.fetchBatchSize,
		}
		if len(afterCursor) > 0 {
			req.After = append([]interface{}(nil), afterCursor...)
		}

		rows, err := e.target.FetchRows(ctx, tableName, req)
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			break
		}

		for _, row := range rows {
			pkValue := tupleValuesFromRow(row, pkColumns)
			if pkValue == nil {
				continue
			}
			cache[FormatPKToken(pkValue)] = true
		}
		afterCursor = cursorValuesFromRow(rows[len(rows)-1], pkColumns)
	}

	e.targetPKTupleCache[tableName] = cache
	return nil
}

func (e *Engine) Cancel() {
	if e.cancelFn != nil {
		e.cancelFn()
	}
}

func (e *Engine) SetOriginFKs(fks map[string][]entity.FKInfo) {
	e.originFKs = fks
}

func (e *Engine) SetOriginPKs(pks map[string][]string) {
	e.originPKs = pks
}

func (e *Engine) SetTargetPKs(pks map[string][]string) {
	e.targetPKs = pks
}

func (e *Engine) SetTargetTables(tables map[string]entity.TableInfo) {
	e.targetTables = tables
}

func (e *Engine) SetColumnGenerationStrategies(strategies map[string]string) {
	e.columnGeneration = strategies
}

func (e *Engine) SetWrapInTransaction(wrap bool) {
	e.wrapInTransaction = wrap
}

func (e *Engine) SetBatchSizes(fetch, insert int) {
	if fetch > 0 {
		e.fetchBatchSize = fetch
	}
	if insert > 0 {
		e.insertBatchSize = insert
	}
}

func (e *Engine) SetPreserveOriginIDs(preserve bool) {
	e.preserveOriginIDs = preserve
}

// pendingRow holds a transformed row waiting to be inserted in a batch.
type pendingRow struct {
	originPK    interface{}
	generatedPK interface{}
	values      []interface{}
}

func (e *Engine) executeStep(ctx context.Context, step entity.MigrationStep, plan entity.MigrationPlan) error {
	mapping := step.TableMapping

	e.log("info", mapping.OriginTable, 0, fmt.Sprintf(
		"Starting migration: %s -> %s (%d rows)",
		mapping.OriginTable, mapping.TargetTable, step.OriginRowCount))

	originColumns := make([]string, len(mapping.ColumnMappings))
	for i, cm := range mapping.ColumnMappings {
		originColumns[i] = cm.OriginColumn
	}

	// Determine PK columns for ordering and ID tracking
	pkColumns := e.originPKs[mapping.OriginTable]
	fetchColumns := buildFetchColumns(originColumns, pkColumns)
	useKeysetPagination := len(pkColumns) > 0

	// Resolve target PK column for generated-key handling.
	targetPKColumns := e.resolveTargetPKColumns(mapping)
	targetPKColumn, targetPKType := e.resolveTargetPK(mapping)
	pkGenerationStrategy := e.resolvePKGenerationStrategy(mapping.TargetTable, targetPKColumn, targetPKType)

	// These are constant for the entire step
	needsNewPK := !step.IsLargest || e.sharedTargets[mapping.TargetTable]
	if needsNewPK &&
		e.preserveOriginIDs &&
		!e.sharedTargets[mapping.TargetTable] &&
		e.canPreserveOriginPK(mapping, pkColumns, targetPKColumns, targetPKColumn, pkGenerationStrategy) {
		needsNewPK = false
	}
	appGeneratesPK := needsNewPK && shouldGeneratePKInApp(pkGenerationStrategy)

	// Pre-build FK rewrite specs for this step.
	fkRewriteSpecs := e.buildFKRewriteSpecs(mapping)
	pkSuppliedByFKRewrite := needsNewPK && targetPKColumn != "" && targetPKRewrittenByFK(targetPKColumn, fkRewriteSpecs)

	var totalProcessed int64
	offset := 0
	var afterCursor []interface{}
	var nextStageID int64 = 1

	// Determine target columns from the mapping (sorted for deterministic order).
	// Exclude the PK column when the database will allocate it during staging.
	targetColumns := make([]string, 0, len(mapping.ColumnMappings))
	targetColumnSet := make(map[string]bool, len(mapping.ColumnMappings)+1)
	for _, cm := range mapping.ColumnMappings {
		if needsNewPK &&
			targetPKColumn != "" &&
			!appGeneratesPK &&
			!pkSuppliedByFKRewrite &&
			cm.TargetColumn == targetPKColumn {
			continue
		}
		targetColumns = append(targetColumns, cm.TargetColumn)
		targetColumnSet[cm.TargetColumn] = true
	}
	if appGeneratesPK && targetPKColumn != "" && !targetColumnSet[targetPKColumn] {
		targetColumns = append(targetColumns, targetPKColumn)
	}
	sort.Strings(targetColumns)

	bulkSpec, err := e.buildBulkLoadSpec(
		mapping,
		targetColumns,
		needsNewPK,
		targetPKColumn,
		appGeneratesPK,
		pkSuppliedByFKRewrite,
	)
	if err != nil {
		return err
	}

	session, err := e.target.BeginBulkLoad(ctx, bulkSpec)
	if err != nil {
		return fmt.Errorf("begin bulk load for %s: %w", mapping.TargetTable, err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = session.Abort(ctx)
		}
	}()

	var pending []entity.StagedRow

	flushStageRows := func() error {
		if len(pending) == 0 {
			return nil
		}
		if err := session.StageRows(ctx, pending); err != nil {
			e.log("error", mapping.OriginTable, totalProcessed,
				fmt.Sprintf("Stage load failed: %v", err))
			return fmt.Errorf("stage rows into %s at row %d: %w",
				mapping.TargetTable, totalProcessed, err)
		}

		e.emitter.Emit("migration:progress", buildStepProgress(mapping, step, plan, totalProcessed))
		pending = pending[:0]
		return nil
	}

	for {
		if err := ctx.Err(); err != nil {
			return err
		}

		fetchRequest := port.FetchRowsRequest{
			Columns: fetchColumns,
			Limit:   e.fetchBatchSize,
		}
		if useKeysetPagination {
			fetchRequest.OrderBy = append([]string(nil), pkColumns...)
			if len(afterCursor) > 0 {
				fetchRequest.After = append([]interface{}(nil), afterCursor...)
			}
		} else {
			fetchRequest.Offset = offset
		}

		fetchedRows, err := e.origin.FetchRows(ctx, mapping.OriginTable, fetchRequest)
		if err != nil {
			e.log("error", mapping.OriginTable, totalProcessed, fmt.Sprintf("Failed to fetch rows: %v", err))
			return err
		}

		if len(fetchedRows) == 0 {
			break
		}

		for _, row := range fetchedRows {
			totalProcessed++

			targetRow, skipRow, err := e.transformRow(ctx, row, mapping, fkRewriteSpecs, step.PseudoForeignKeys)
			if err != nil {
				rowJSON, _ := json.Marshal(row)
				e.log("error", mapping.OriginTable, totalProcessed,
					fmt.Sprintf("Transform failed: %v", err))
				e.emitter.Emit("migration:log", entity.LogEntry{
					Timestamp: time.Now(),
					Level:     "error",
					Table:     mapping.OriginTable,
					Row:       totalProcessed,
					Message:   fmt.Sprintf("Transform failed: %v", err),
					Data:      string(rowJSON),
				})
				return fmt.Errorf("row %d in %s: %w", totalProcessed, mapping.OriginTable, err)
			}
			if skipRow {
				e.log("info", mapping.OriginTable, totalProcessed, "Skipped row (pseudo foreign key resolution)")
				continue
			}

			// Skip row if any SkipNullColumns have nil values
			if e.shouldSkipRow(row, mapping) {
				e.log("info", mapping.OriginTable, totalProcessed, "Skipped row (null in skip column)")
				continue
			}

			originPK := e.extractPK(row, mapping)
			candidatePK := interface{}(nil)

			if appGeneratesPK {
				nextPK, err := newGeneratedPK(pkGenerationStrategy)
				if err != nil {
					return fmt.Errorf("generate %s for %s.%s: %w", pkGenerationStrategy, mapping.TargetTable, targetPKColumn, err)
				}
				targetRow[targetPKColumn] = nextPK
				candidatePK = nextPK
			}

			pending = append(pending, buildStagedRow(nextStageID, originPK, targetRow, targetColumns, candidatePK))
			nextStageID++

			if len(pending) >= e.insertBatchSize {
				if err := flushStageRows(); err != nil {
					return err
				}
			}
		}

		if useKeysetPagination {
			afterCursor = cursorValuesFromRow(fetchedRows[len(fetchedRows)-1], pkColumns)
		} else {
			offset += e.fetchBatchSize
		}
	}

	if err := flushStageRows(); err != nil {
		return err
	}

	result, err := session.Commit(ctx)
	if err != nil {
		e.log("error", mapping.OriginTable, totalProcessed,
			fmt.Sprintf("Bulk load commit failed: %v", err))
		return fmt.Errorf("commit bulk load into %s: %w", mapping.TargetTable, err)
	}
	committed = true

	for _, resolved := range result.IDMappings {
		if resolved.OriginPKToken == "" {
			continue
		}
		e.tracker.RecordToken(mapping.OriginTable, resolved.OriginPKToken, resolved.TargetPK)
	}

	e.log("info", mapping.OriginTable, 0, buildStepCompletionMessage(mapping, totalProcessed, result))

	return nil
}

func (e *Engine) buildBulkLoadSpec(
	mapping entity.TableMapping,
	targetColumns []string,
	needsNewPK bool,
	targetPKColumn string,
	appGeneratesPK bool,
	pkSuppliedByFKRewrite bool,
) (entity.BulkLoadSpec, error) {
	table := e.targetTables[mapping.TargetTable]
	spec := entity.BulkLoadSpec{
		TargetTable:             mapping.TargetTable,
		TargetColumns:           append([]string(nil), targetColumns...),
		TargetPKColumn:          targetPKColumn,
		PKGenerationMode:        entity.BulkLoadPKGenerationNone,
		SkipDuplicates:          mapping.SkipDuplicateErrors,
		NeedsNewPK:              needsNewPK,
		TargetUniqueConstraints: append([]entity.UniqueConstraint(nil), table.UniqueConstraints...),
		TargetTableInfo:         table,
	}
	if needsNewPK && targetPKColumn != "" {
		if appGeneratesPK {
			spec.PKGenerationMode = entity.BulkLoadPKGenerationApp
		} else if pkSuppliedByFKRewrite {
			spec.PKGenerationMode = entity.BulkLoadPKGenerationNone
		} else if databaseGeneratedPKAvailable(table, targetPKColumn) {
			spec.PKGenerationMode = entity.BulkLoadPKGenerationDatabaseDefault
		} else {
			return entity.BulkLoadSpec{}, fmt.Errorf(
				"step %s -> %s requires recreated target IDs, but target table %s.%s has no database default/identity generation",
				mapping.OriginTable,
				mapping.TargetTable,
				mapping.TargetTable,
				targetPKColumn,
			)
		}
	}
	if mapping.SkipDuplicateErrors && needsNewPK {
		constraint, ok := entity.FindCoveredUniqueConstraint(targetColumns, spec.TargetUniqueConstraints)
		if !ok {
			return entity.BulkLoadSpec{}, fmt.Errorf(
				"step %s -> %s skips duplicates and requires new target IDs, but target table %s has no unique constraint fully covered by staged columns (%s)",
				mapping.OriginTable,
				mapping.TargetTable,
				mapping.TargetTable,
				strings.Join(targetColumns, ", "),
			)
		}
		spec.ReconcileConstraint = constraint
	}
	return spec, nil
}

func databaseGeneratedPKAvailable(table entity.TableInfo, targetPKColumn string) bool {
	if strings.TrimSpace(targetPKColumn) == "" {
		return false
	}
	for _, column := range table.Columns {
		if column.Name != targetPKColumn {
			continue
		}
		if column.IsAutoIncrement {
			return true
		}
		return column.DefaultValue != nil && strings.TrimSpace(*column.DefaultValue) != ""
	}
	return false
}

func buildStagedRow(
	stageID int64,
	originPK interface{},
	targetRow map[string]interface{},
	targetColumns []string,
	candidatePK interface{},
) entity.StagedRow {
	originPKToken := ""
	if originPK != nil {
		originPKToken = FormatPKToken(originPK)
	}

	return entity.StagedRow{
		StageID:       stageID,
		OriginPKToken: originPKToken,
		Values:        orderedTargetValues(targetRow, targetColumns),
		CandidatePK:   candidatePK,
	}
}

func orderedTargetValues(targetRow map[string]interface{}, targetColumns []string) []interface{} {
	values := make([]interface{}, len(targetColumns))
	for i, col := range targetColumns {
		values[i] = targetRow[col]
	}
	return values
}

func buildStepProgress(
	mapping entity.TableMapping,
	step entity.MigrationStep,
	plan entity.MigrationPlan,
	totalProcessed int64,
) entity.MigrationProgress {
	return entity.MigrationProgress{
		CurrentTable:  mapping.OriginTable,
		CurrentStep:   step.Order,
		TotalSteps:    len(plan.Steps),
		RowsProcessed: totalProcessed,
		TotalRows:     step.OriginRowCount,
		Status:        "running",
	}
}

func buildStepCompletionMessage(
	mapping entity.TableMapping,
	totalProcessed int64,
	result entity.BulkLoadResult,
) string {
	if result.SkippedRows == 0 {
		return fmt.Sprintf(
			"Completed: %s -> %s (%d rows migrated)",
			mapping.OriginTable, mapping.TargetTable, totalProcessed,
		)
	}

	return fmt.Sprintf(
		"Completed: %s -> %s (%d rows processed, %d inserted, %d skipped)",
		mapping.OriginTable, mapping.TargetTable, totalProcessed, result.InsertedRows, result.SkippedRows,
	)
}

func buildFetchColumns(mappedColumns []string, pkColumns []string) []string {
	seen := make(map[string]bool, len(mappedColumns)+len(pkColumns))
	fetchColumns := make([]string, 0, len(mappedColumns)+len(pkColumns))

	for _, column := range mappedColumns {
		if seen[column] {
			continue
		}
		seen[column] = true
		fetchColumns = append(fetchColumns, column)
	}
	for _, column := range pkColumns {
		if seen[column] {
			continue
		}
		seen[column] = true
		fetchColumns = append(fetchColumns, column)
	}

	return fetchColumns
}

func cursorValuesFromRow(row map[string]interface{}, pkColumns []string) []interface{} {
	if len(pkColumns) == 0 {
		return nil
	}

	values := make([]interface{}, len(pkColumns))
	for i, column := range pkColumns {
		values[i] = row[column]
	}
	return values
}

// buildFKRewriteSpecs resolves FK tuples from the origin row into the mapped
// target columns so composite keys can be rewritten as a unit.
func (e *Engine) buildFKRewriteSpecs(mapping entity.TableMapping) []fkRewriteSpec {
	fks := e.originFKs[mapping.OriginTable]
	if len(fks) == 0 {
		return nil
	}

	targetColumnByOrigin := make(map[string]string, len(mapping.ColumnMappings))
	for _, cm := range mapping.ColumnMappings {
		targetColumnByOrigin[cm.OriginColumn] = cm.TargetColumn
	}

	var specs []fkRewriteSpec
	for _, fk := range fks {
		orderedOriginColumns, ok := e.fkLookupOriginColumns(fk)
		if !ok {
			continue
		}

		targetColumns := make([]string, 0, len(orderedOriginColumns))
		skip := false
		for _, originColumn := range orderedOriginColumns {
			targetColumn, ok := targetColumnByOrigin[originColumn]
			if !ok {
				skip = true
				break
			}
			targetColumns = append(targetColumns, targetColumn)
		}
		if skip || len(targetColumns) == 0 {
			continue
		}

		targetPKColumns := e.targetPKColumnsForOrigin(fk.ReferencedTable)
		if len(targetPKColumns) > 0 && len(targetPKColumns) != len(targetColumns) {
			continue
		}

		specs = append(specs, fkRewriteSpec{
			referencedOriginTable: fk.ReferencedTable,
			originColumns:         orderedOriginColumns,
			targetColumns:         targetColumns,
			issueID:               buildTupleIssueID("fk_missing_reference", mapping.OriginTable, mapping.TargetTable, orderedOriginColumns, targetColumns),
		})
	}
	return specs
}

func buildTupleIssueID(issueType string, originTable string, targetTable string, originColumns []string, targetColumns []string) string {
	return strings.Join([]string{
		issueType,
		originTable,
		targetTable,
		strings.Join(originColumns, "|"),
		strings.Join(targetColumns, "|"),
	}, ":")
}

func targetPKRewrittenByFK(targetPKColumn string, specs []fkRewriteSpec) bool {
	for _, spec := range specs {
		for _, targetColumn := range spec.targetColumns {
			if targetColumn == targetPKColumn {
				return true
			}
		}
	}
	return false
}

func tupleResolutionForIssue(rules []entity.TupleResolutionRule, issueID string) string {
	for _, rule := range rules {
		if rule.IssueID == issueID {
			return rule.Resolution
		}
	}
	return ""
}

func (e *Engine) transformRow(
	ctx context.Context,
	row map[string]interface{},
	mapping entity.TableMapping,
	fkRewriteSpecs []fkRewriteSpec,
	pseudoSpecs []entity.CompiledPseudoFKPlan,
) (map[string]interface{}, bool, error) {
	_ = ctx
	targetRow := make(map[string]interface{}, len(mapping.ColumnMappings))

	for _, cm := range mapping.ColumnMappings {
		val := row[cm.OriginColumn]

		if strings.TrimSpace(cm.TransformExpression) != "" || len(cm.TransformRules) > 0 {
			transformed, err := rule.ApplyTransforms(val, cm.TransformExpression, cm.TransformRules, cm.TargetType)
			if err != nil {
				return nil, false, fmt.Errorf("column %s: %w", cm.OriginColumn, err)
			}
			if rule.IsSkipRow(transformed) {
				return nil, true, nil
			}
			val = transformed
		}

		targetRow[cm.TargetColumn] = val
	}

	// Rewrite FK values using the ID tracker.
	for _, spec := range fkRewriteSpecs {
		originFKValue := tupleValuesFromRow(row, spec.originColumns)
		if originFKValue == nil {
			continue
		}
		newID, ok := e.tracker.Lookup(spec.referencedOriginTable, originFKValue)
		if !ok {
			switch tupleResolutionForIssue(mapping.TupleResolutions, spec.issueID) {
			case entity.ValidationResolutionSkipRow:
				return nil, true, nil
			case entity.ValidationResolutionNullTuple:
				setTupleValues(targetRow, spec.targetColumns, nil)
			}
			continue
		}
		if err := applyFKRewrite(targetRow, spec.targetColumns, newID); err != nil {
			return nil, false, fmt.Errorf("rewrite foreign key %s (%s): %w",
				strings.Join(spec.targetColumns, ","), spec.referencedOriginTable, err)
		}
	}

	for _, pseudo := range pseudoSpecs {
		if len(pseudo.LocalTargetColumns) == 0 {
			continue
		}

		switch tupleNullState(targetRow, pseudo.LocalTargetColumns) {
		case tupleStateAllNull:
			continue
		case tupleStatePartialNull:
			switch pseudo.PartialNullResolution {
			case entity.ValidationResolutionSkipRow:
				return nil, true, nil
			case entity.ValidationResolutionNullTuple:
				setTupleValues(targetRow, pseudo.LocalTargetColumns, nil)
			}
			continue
		}

		rewritten, err := e.resolvePseudoFKRewrite(row, pseudo)
		if err != nil {
			return nil, false, err
		}
		if rewritten != nil {
			if err := applyFKRewrite(targetRow, pseudo.LocalTargetColumns, rewritten); err != nil {
				return nil, false, fmt.Errorf("rewrite pseudo foreign key %s (%s): %w", pseudo.Name, pseudo.ReferencedTargetTable, err)
			}
			continue
		}

		if e.liveTargetTupleExists(pseudo.ReferencedTargetTable, targetRow, pseudo.LocalTargetColumns) {
			continue
		}

		switch pseudo.OnMissingAction {
		case entity.PseudoFKOnMissingSetNull:
			setTupleValues(targetRow, pseudo.LocalTargetColumns, nil)
		case entity.PseudoFKOnMissingKeepOld:
			// Keep the current tuple as-is.
		default:
			return nil, false, fmt.Errorf("pseudo foreign key %s uses unsupported missing action %q", pseudo.Name, pseudo.OnMissingAction)
		}
	}

	return targetRow, false, nil
}

func (e *Engine) resolvePseudoFKRewrite(row map[string]interface{}, pseudo entity.CompiledPseudoFKPlan) (interface{}, error) {
	lookups := pseudo.OriginLookups()
	if len(lookups) == 0 {
		return nil, nil
	}

	for _, lookup := range lookups {
		originTuple := tupleValuesFromRow(row, lookup.LocalOriginColumns)
		if originTuple == nil {
			continue
		}
		if newID, ok := e.tracker.Lookup(lookup.OriginTable, originTuple); ok {
			return newID, nil
		}
	}

	return nil, nil
}

func (e *Engine) liveTargetTupleExists(tableName string, targetRow map[string]interface{}, targetColumns []string) bool {
	cache := e.targetPKTupleCache[tableName]
	if len(cache) == 0 {
		return false
	}

	tupleValue := tupleValuesFromTargetRow(targetRow, targetColumns)
	if tupleValue == nil {
		return false
	}

	return cache[FormatPKToken(tupleValue)]
}

func (e *Engine) fkLookupOriginColumns(fk entity.FKInfo) ([]string, bool) {
	localColumns := fk.LocalColumns()
	remoteColumns := fk.RemoteColumns()
	if len(localColumns) == 0 {
		return nil, false
	}

	referencedPK := e.originPKs[fk.ReferencedTable]
	if len(referencedPK) == 0 {
		return nil, false
	}

	if len(referencedPK) == 1 && len(localColumns) == 1 {
		return localColumns, true
	}
	if len(localColumns) != len(remoteColumns) {
		return nil, false
	}

	localByRemote := make(map[string]string, len(remoteColumns))
	for i, remoteColumn := range remoteColumns {
		localByRemote[remoteColumn] = localColumns[i]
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

func (e *Engine) targetPKColumnsForOrigin(originTable string) []string {
	targetTable := e.originToTarget[originTable]
	if targetTable == "" {
		return nil
	}
	if table, ok := e.targetTables[targetTable]; ok && len(table.PrimaryKey) > 0 {
		return append([]string(nil), table.PrimaryKey...)
	}
	if pkColumns := e.targetPKs[targetTable]; len(pkColumns) > 0 {
		return append([]string(nil), pkColumns...)
	}
	return nil
}

func tupleValuesFromRow(row map[string]interface{}, columns []string) interface{} {
	if len(columns) == 0 {
		return nil
	}
	if len(columns) == 1 {
		return row[columns[0]]
	}

	values := make([]interface{}, len(columns))
	for i, column := range columns {
		value, ok := row[column]
		if !ok || value == nil {
			return nil
		}
		values[i] = value
	}
	return values
}

func tupleValuesFromTargetRow(row map[string]interface{}, columns []string) interface{} {
	if len(columns) == 0 {
		return nil
	}
	if len(columns) == 1 {
		return row[columns[0]]
	}

	values := make([]interface{}, len(columns))
	for i, column := range columns {
		value, ok := row[column]
		if !ok || value == nil {
			return nil
		}
		values[i] = value
	}
	return values
}

type tupleState int

const (
	tupleStateAllNull tupleState = iota
	tupleStatePartialNull
	tupleStateNoNull
)

func tupleNullState(row map[string]interface{}, columns []string) tupleState {
	if len(columns) == 0 {
		return tupleStateAllNull
	}

	nulls := 0
	for _, column := range columns {
		if row[column] == nil {
			nulls++
		}
	}
	switch {
	case nulls == len(columns):
		return tupleStateAllNull
	case nulls > 0:
		return tupleStatePartialNull
	default:
		return tupleStateNoNull
	}
}

func setTupleValues(row map[string]interface{}, columns []string, value interface{}) {
	for _, column := range columns {
		row[column] = value
	}
}

func applyFKRewrite(targetRow map[string]interface{}, targetColumns []string, newID interface{}) error {
	if len(targetColumns) == 0 {
		return nil
	}
	if len(targetColumns) == 1 {
		targetRow[targetColumns[0]] = newID
		return nil
	}

	values, ok := newID.([]interface{})
	if !ok {
		return fmt.Errorf("expected composite target key for columns %s, got %T", strings.Join(targetColumns, ","), newID)
	}
	if len(values) != len(targetColumns) {
		return fmt.Errorf("expected %d target key values, got %d", len(targetColumns), len(values))
	}
	for i, column := range targetColumns {
		targetRow[column] = values[i]
	}
	return nil
}

func (e *Engine) extractPK(row map[string]interface{}, mapping entity.TableMapping) interface{} {
	pkColumns := e.originPKs[mapping.OriginTable]
	if len(pkColumns) == 0 {
		return nil
	}
	if len(pkColumns) == 1 {
		return row[pkColumns[0]]
	}
	// Composite PK
	composite := make([]interface{}, len(pkColumns))
	for i, col := range pkColumns {
		composite[i] = row[col]
	}
	return composite
}

// resolveTargetPK returns the target table's single-column PK name and type.
// Returns empty values if the target has no PK or a composite PK.
func (e *Engine) resolveTargetPK(mapping entity.TableMapping) (string, string) {
	if table, ok := e.targetTables[mapping.TargetTable]; ok {
		if len(table.PrimaryKey) == 1 {
			column := table.PrimaryKey[0]
			for _, col := range table.Columns {
				if col.Name == column {
					return column, col.DataType
				}
			}
			return column, ""
		}
		return "", ""
	}

	pkColumns := e.targetPKs[mapping.TargetTable]
	if len(pkColumns) == 1 {
		return pkColumns[0], ""
	}
	return "", ""
}

func (e *Engine) resolveTargetPKColumns(mapping entity.TableMapping) []string {
	if table, ok := e.targetTables[mapping.TargetTable]; ok && len(table.PrimaryKey) > 0 {
		return append([]string(nil), table.PrimaryKey...)
	}
	if pkColumns := e.targetPKs[mapping.TargetTable]; len(pkColumns) > 0 {
		return append([]string(nil), pkColumns...)
	}
	return nil
}

func (e *Engine) resolvePKGenerationStrategy(tableName, columnName, dataType string) string {
	if tableName != "" && columnName != "" {
		if strategy, ok := e.columnGeneration[tableName+"."+columnName]; ok {
			return strategy
		}
	}
	if isUUIDType(dataType) {
		return "uuidv7"
	}
	return ""
}

func (e *Engine) canPreserveOriginPK(
	mapping entity.TableMapping,
	originPKColumns []string,
	targetPKColumns []string,
	targetPKColumn string,
	pkGenerationStrategy string,
) bool {
	if len(originPKColumns) == 0 || len(targetPKColumns) == 0 || len(originPKColumns) != len(targetPKColumns) {
		return false
	}
	if pkHasMismatch(mapping, originPKColumns) {
		return false
	}

	originPKSet := make(map[string]bool, len(originPKColumns))
	targetPKSet := make(map[string]bool, len(targetPKColumns))
	for _, column := range originPKColumns {
		originPKSet[column] = true
	}
	for _, column := range targetPKColumns {
		targetPKSet[column] = true
	}

	mappedOriginPKs := make(map[string]bool, len(originPKColumns))
	mappedTargetPKs := make(map[string]bool, len(targetPKColumns))
	for _, cm := range mapping.ColumnMappings {
		if !originPKSet[cm.OriginColumn] {
			continue
		}
		if !targetPKSet[cm.TargetColumn] {
			return false
		}
		mappedOriginPKs[cm.OriginColumn] = true
		mappedTargetPKs[cm.TargetColumn] = true
	}

	if len(mappedOriginPKs) != len(originPKColumns) || len(mappedTargetPKs) != len(targetPKColumns) {
		return false
	}
	if len(targetPKColumns) == 1 {
		return targetPKColumn != "" && pkGenerationStrategy == ""
	}

	for _, column := range targetPKColumns {
		if strings.TrimSpace(e.columnGeneration[mapping.TargetTable+"."+column]) != "" {
			return false
		}
	}

	return true
}

func (e *Engine) shouldSkipRow(row map[string]interface{}, mapping entity.TableMapping) bool {
	for _, col := range mapping.SkipNullColumns {
		if row[col] == nil {
			return true
		}
	}
	return false
}

func (e *Engine) log(level, table string, row int64, message string) {
	e.emitter.Emit("migration:log", entity.LogEntry{
		Timestamp: time.Now(),
		Level:     level,
		Table:     table,
		Row:       row,
		Message:   message,
	})
}

func shouldGeneratePKInApp(strategy string) bool {
	switch strings.ToLower(strings.TrimSpace(strategy)) {
	case "uuidv4", "uuidv7":
		return true
	default:
		return false
	}
}

// pkHasMismatch returns true if any origin PK column is mapped with HasMismatch == true.
func pkHasMismatch(mapping entity.TableMapping, pkColumns []string) bool {
	pkSet := make(map[string]bool, len(pkColumns))
	for _, col := range pkColumns {
		pkSet[col] = true
	}
	for _, cm := range mapping.ColumnMappings {
		if pkSet[cm.OriginColumn] && cm.HasMismatch {
			return true
		}
	}
	return false
}

func newGeneratedPK(strategy string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(strategy)) {
	case "uuidv4":
		return uuid.NewString(), nil
	case "uuidv7":
		value, err := uuid.NewV7()
		if err != nil {
			return "", err
		}
		return value.String(), nil
	default:
		return "", fmt.Errorf("unsupported generation strategy %q", strategy)
	}
}

func isUUIDType(dataType string) bool {
	return strings.ToLower(strings.TrimSpace(dataType)) == "uuid"
}
