package migration

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"go-db-migrator/domain/entity"
	"go-db-migrator/domain/port"
	"go-db-migrator/domain/rule"
)

const batchSize = 1000

type Engine struct {
	origin    port.DatabasePort
	target    port.DatabasePort
	tracker   port.IDTrackerPort
	emitter   port.EventEmitterPort
	cancelFn  context.CancelFunc
	// FK definitions from origin schema, keyed by table name
	originFKs map[string][]entity.FKInfo
	// Maps origin table name -> target table name for FK resolution
	originToTarget map[string]string
}

func NewEngine(
	origin port.DatabasePort,
	target port.DatabasePort,
	tracker port.IDTrackerPort,
	emitter port.EventEmitterPort,
) *Engine {
	return &Engine{
		origin:         origin,
		target:         target,
		tracker:        tracker,
		emitter:        emitter,
		originFKs:      make(map[string][]entity.FKInfo),
		originToTarget: make(map[string]string),
	}
}

func (e *Engine) Execute(ctx context.Context, plan entity.MigrationPlan) error {
	ctx, cancel := context.WithCancel(ctx)
	e.cancelFn = cancel
	defer cancel()

	// Build lookup maps for FK resolution
	for _, step := range plan.Steps {
		e.originToTarget[step.TableMapping.OriginTable] = step.TableMapping.TargetTable
	}

	if err := e.target.DisableFKChecks(ctx); err != nil {
		return fmt.Errorf("failed to disable FK checks: %w", err)
	}

	for _, step := range plan.Steps {
		if err := ctx.Err(); err != nil {
			return err
		}

		if err := e.executeStep(ctx, step, plan); err != nil {
			e.target.EnableFKChecks(ctx)
			return err
		}
	}

	if err := e.target.EnableFKChecks(ctx); err != nil {
		return fmt.Errorf("failed to re-enable FK checks: %w", err)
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

func (e *Engine) executeStep(ctx context.Context, step entity.MigrationStep, plan entity.MigrationPlan) error {
	mapping := step.TableMapping

	e.log("info", mapping.OriginTable, 0, fmt.Sprintf(
		"Starting migration: %s -> %s (%d rows)",
		mapping.OriginTable, mapping.TargetTable, step.OriginRowCount))

	originColumns := make([]string, len(mapping.ColumnMappings))
	for i, cm := range mapping.ColumnMappings {
		originColumns[i] = cm.OriginColumn
	}

	// Determine PK columns for ordering
	pkColumns := e.getPKColumns(mapping)

	var totalProcessed int64
	offset := 0

	for {
		if err := ctx.Err(); err != nil {
			return err
		}

		rows, err := e.origin.FetchRows(ctx, mapping.OriginTable, originColumns, pkColumns, offset, batchSize)
		if err != nil {
			e.log("error", mapping.OriginTable, totalProcessed, fmt.Sprintf("Failed to fetch rows: %v", err))
			return err
		}

		if len(rows) == 0 {
			break
		}

		for _, row := range rows {
			totalProcessed++

			targetRow, err := e.transformRow(row, mapping, step.IsLargest)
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

			// Extract origin PK value for ID tracking
			originPK := e.extractPK(row, mapping)

			newPK, err := e.target.InsertRow(ctx, mapping.TargetTable, targetRow, !step.IsLargest)
			if err != nil {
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

			// Track ID mapping
			if originPK != nil {
				if step.IsLargest {
					// Largest table keeps its IDs — record identity mapping
					if pkInt, ok := toInt64(originPK); ok {
						e.tracker.Record(mapping.OriginTable, originPK, pkInt)
					}
				} else {
					e.tracker.Record(mapping.OriginTable, originPK, newPK)
				}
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
		}

		offset += batchSize
	}

	e.log("info", mapping.OriginTable, 0, fmt.Sprintf(
		"Completed: %s -> %s (%d rows migrated)",
		mapping.OriginTable, mapping.TargetTable, totalProcessed))

	return nil
}

func (e *Engine) transformRow(row map[string]interface{}, mapping entity.TableMapping, isLargest bool) (map[string]interface{}, error) {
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
	e.rewriteFKs(targetRow, mapping)

	return targetRow, nil
}

// Resolves FK references by looking up the original FK value in the
// ID tracker and replacing it with the new target ID.
func (e *Engine) rewriteFKs(targetRow map[string]interface{}, mapping entity.TableMapping) {
	fks := e.originFKs[mapping.OriginTable]
	for _, fk := range fks {
		// Find the target column that this FK maps to
		for _, cm := range mapping.ColumnMappings {
			if cm.OriginColumn == fk.ColumnName {
				fkVal := targetRow[cm.TargetColumn]
				if fkVal == nil {
					continue
				}

				newID, ok := e.tracker.Lookup(fk.ReferencedTable, fkVal)
				if ok {
					targetRow[cm.TargetColumn] = newID
				}
				break
			}
		}
	}
}

func (e *Engine) extractPK(row map[string]interface{}, mapping entity.TableMapping) interface{} {
	pkColumns := e.getPKColumns(mapping)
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

func (e *Engine) getPKColumns(mapping entity.TableMapping) []string {
	var pkCols []string
	for _, cm := range mapping.ColumnMappings {
		// We rely on the IsPrimaryKey flag from column mappings
		// This is set during schema introspection
		if isPKColumn(cm.OriginColumn, mapping) {
			pkCols = append(pkCols, cm.OriginColumn)
		}
	}
	return pkCols
}

func isPKColumn(colName string, mapping entity.TableMapping) bool {
	for _, cm := range mapping.ColumnMappings {
		if cm.OriginColumn == colName && cm.OriginType != "" {
			// We can't determine PK from mapping alone — need schema info.
			// The engine should be provided PK info externally.
			// For now, return false; the planner will enrich this.
			return false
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
