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
	// Maps origin table name -> target table name for FK resolution
	originToTarget map[string]string
	// Target tables that receive rows from multiple origin tables
	sharedTargets map[string]bool
	// Whether to wrap the entire migration in a single transaction
	wrapInTransaction bool
	// Configurable batch sizes
	fetchBatchSize  int
	insertBatchSize int
}

func NewEngine(
	origin port.DatabasePort,
	target port.DatabasePort,
	tracker port.IDTrackerPort,
	emitter port.EventEmitterPort,
) *Engine {
	return &Engine{
		origin:          origin,
		target:          target,
		tracker:         tracker,
		emitter:         emitter,
		originFKs:       make(map[string][]entity.FKInfo),
		originPKs:       make(map[string][]string),
		targetPKs:       make(map[string][]string),
		originToTarget:  make(map[string]string),
		fetchBatchSize:  defaultFetchBatchSize,
		insertBatchSize: defaultInsertBatchSize,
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

// pendingRow holds a transformed row waiting to be inserted in a batch.
type pendingRow struct {
	originPK interface{}
	values   []interface{}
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

	// Resolve target PK column for RETURNING clause
	targetPKColumn := e.resolveTargetPKColumn(mapping)

	// These are constant for the entire step
	needsNewPK := !step.IsLargest || e.sharedTargets[mapping.TargetTable]
	returnPKCol := ""
	if needsNewPK && targetPKColumn != "" {
		returnPKCol = targetPKColumn
	}

	// Pre-build FK lookup map: targetColumn -> referencedTable
	fkLookup := e.buildFKLookup(mapping)

	// When skipDuplicates AND needsNewPK, we can't reliably correlate
	// returned PKs to input rows, so fall back to row-by-row insertion.
	useRowByRow := mapping.SkipDuplicateErrors && needsNewPK && returnPKCol != ""

	var totalProcessed int64
	offset := 0

	// Determine target columns from the mapping (sorted for deterministic order).
	// Exclude the PK column if we're auto-generating it.
	targetColumns := make([]string, 0, len(mapping.ColumnMappings))
	for _, cm := range mapping.ColumnMappings {
		if returnPKCol != "" && cm.TargetColumn == returnPKCol {
			continue
		}
		targetColumns = append(targetColumns, cm.TargetColumn)
	}
	sort.Strings(targetColumns)

	var pending []pendingRow

	flushBatch := func() error {
		if len(pending) == 0 {
			return nil
		}

		rows := make([][]interface{}, len(pending))
		originPKs := make([]interface{}, len(pending))
		for i, p := range pending {
			rows[i] = p.values
			originPKs[i] = p.originPK
		}

		generatedPKs, err := e.target.InsertBatch(
			ctx, mapping.TargetTable, targetColumns, rows,
			returnPKCol, mapping.SkipDuplicateErrors,
		)
		if err != nil {
			e.log("error", mapping.OriginTable, totalProcessed,
				fmt.Sprintf("Batch insert failed: %v", err))
			return fmt.Errorf("batch insert into %s at row %d: %w",
				mapping.TargetTable, totalProcessed, err)
		}

		// Record ID mappings
		if needsNewPK && returnPKCol != "" && len(generatedPKs) > 0 {
			for i, pk := range generatedPKs {
				if i < len(originPKs) && originPKs[i] != nil {
					e.tracker.Record(mapping.OriginTable, originPKs[i], pk)
				}
			}
		} else if !needsNewPK {
			for _, p := range pending {
				if p.originPK != nil {
					if pkInt, ok := toInt64(p.originPK); ok {
						e.tracker.Record(mapping.OriginTable, p.originPK, pkInt)
					}
				}
			}
		}

		e.emitter.Emit("migration:progress", entity.MigrationProgress{
			CurrentTable:  mapping.OriginTable,
			CurrentStep:   step.Order,
			TotalSteps:    len(plan.Steps),
			RowsProcessed: totalProcessed,
			TotalRows:     step.OriginRowCount,
			Status:        "running",
		})

		pending = pending[:0]
		return nil
	}

	for {
		if err := ctx.Err(); err != nil {
			return err
		}

		fetchedRows, err := e.origin.FetchRows(ctx, mapping.OriginTable, originColumns, pkColumns, offset, e.fetchBatchSize)
		if err != nil {
			e.log("error", mapping.OriginTable, totalProcessed, fmt.Sprintf("Failed to fetch rows: %v", err))
			return err
		}

		if len(fetchedRows) == 0 {
			break
		}

		for _, row := range fetchedRows {
			totalProcessed++

			targetRow, err := e.transformRow(row, mapping, fkLookup)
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

			// Skip row if any SkipNullColumns have nil values
			if e.shouldSkipRow(row, mapping) {
				e.log("info", mapping.OriginTable, totalProcessed, "Skipped row (null in skip column)")
				continue
			}

			originPK := e.extractPK(row, mapping)

			if useRowByRow {
				// Fallback: row-by-row when skipDuplicates + needsNewPK
				if returnPKCol != "" {
					delete(targetRow, returnPKCol)
				}
				newPK, err := e.target.InsertRow(ctx, mapping.TargetTable, targetRow, returnPKCol)
				if err != nil {
					if mapping.SkipDuplicateErrors && isDuplicateKeyError(err) {
						e.log("warn", mapping.OriginTable, totalProcessed,
							fmt.Sprintf("Skipped duplicate row: %v", err))
						continue
					}
					rowJSON, _ := json.Marshal(row)
					e.log("error", mapping.OriginTable, totalProcessed,
						fmt.Sprintf("Insert failed: %v", err))
					e.emitter.Emit("migration:log", entity.LogEntry{
						Timestamp: time.Now(),
						Level:     "error",
						Table:     mapping.OriginTable,
						Row:       totalProcessed,
						Message:   fmt.Sprintf("Insert failed: %v", err),
						Data:      string(rowJSON),
					})
					return fmt.Errorf("row %d in %s: %w", totalProcessed, mapping.OriginTable, err)
				}
				if originPK != nil {
					e.tracker.Record(mapping.OriginTable, originPK, newPK)
				}
				if totalProcessed%100 == 0 {
					e.emitter.Emit("migration:progress", entity.MigrationProgress{
						CurrentTable:  mapping.OriginTable,
						CurrentStep:   step.Order,
						TotalSteps:    len(plan.Steps),
						RowsProcessed: totalProcessed,
						TotalRows:     step.OriginRowCount,
						Status:        "running",
					})
				}
				continue
			}

			// Batch path: convert map to ordered slice matching targetColumns
			values := make([]interface{}, len(targetColumns))
			for i, col := range targetColumns {
				values[i] = targetRow[col]
			}

			pending = append(pending, pendingRow{originPK: originPK, values: values})

			if len(pending) >= e.insertBatchSize {
				if err := flushBatch(); err != nil {
					return err
				}
			}
		}

		offset += e.fetchBatchSize
	}

	// Flush remaining rows
	if err := flushBatch(); err != nil {
		return err
	}

	e.log("info", mapping.OriginTable, 0, fmt.Sprintf(
		"Completed: %s -> %s (%d rows migrated)",
		mapping.OriginTable, mapping.TargetTable, totalProcessed))

	return nil
}

// buildFKLookup creates a map from target column name to the origin table
// that the FK references, eliminating the nested loop in rewriteFKs.
func (e *Engine) buildFKLookup(mapping entity.TableMapping) map[string]string {
	fks := e.originFKs[mapping.OriginTable]
	if len(fks) == 0 {
		return nil
	}

	lookup := make(map[string]string, len(fks))
	for _, fk := range fks {
		for _, cm := range mapping.ColumnMappings {
			if cm.OriginColumn == fk.ColumnName {
				lookup[cm.TargetColumn] = fk.ReferencedTable
				break
			}
		}
	}
	return lookup
}

func (e *Engine) transformRow(row map[string]interface{}, mapping entity.TableMapping, fkLookup map[string]string) (map[string]interface{}, error) {
	targetRow := make(map[string]interface{}, len(mapping.ColumnMappings))

	for _, cm := range mapping.ColumnMappings {
		val := row[cm.OriginColumn]

		// Apply transform rules if there's a type mismatch
		if cm.HasMismatch && len(cm.TransformRules) > 0 {
			transformed, err := rule.ApplyRules(val, cm.TransformRules, cm.TargetType)
			if err != nil {
				return nil, fmt.Errorf("column %s: %w", cm.OriginColumn, err)
			}
			val = transformed
		}

		targetRow[cm.TargetColumn] = val
	}

	// Rewrite FK values using the ID tracker
	for targetCol, refTable := range fkLookup {
		fkVal := targetRow[targetCol]
		if fkVal == nil {
			continue
		}
		if newID, ok := e.tracker.Lookup(refTable, fkVal); ok {
			targetRow[targetCol] = newID
		}
	}

	return targetRow, nil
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

// resolveTargetPKColumn returns the target table's single-column PK name.
// Returns empty string if the target has no PK or a composite PK.
func (e *Engine) resolveTargetPKColumn(mapping entity.TableMapping) string {
	pkColumns := e.targetPKs[mapping.TargetTable]
	if len(pkColumns) == 1 {
		return pkColumns[0]
	}
	return ""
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

func isDuplicateKeyError(err error) bool {
	msg := err.Error()
	// PostgreSQL: "duplicate key value violates unique constraint"
	// MySQL: "Duplicate entry ... for key" or error code 1062
	return strings.Contains(msg, "duplicate key") ||
		strings.Contains(msg, "Duplicate entry") ||
		strings.Contains(msg, "Error 1062")
}

func toInt64(v interface{}) (int64, bool) {
	switch val := v.(type) {
	case int64:
		return val, true
	case int:
		return int64(val), true
	case int32:
		return int64(val), true
	case float64:
		return int64(val), true
	case string:
		return 0, false
	default:
		return 0, false
	}
}
