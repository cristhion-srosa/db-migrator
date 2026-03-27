package database

import "db-migrator/domain/entity"

type fkAccumulatorKey struct {
	table      string
	constraint string
}

type fkAccumulator struct {
	tableName string
	fk        entity.FKInfo
}

func appendFKPart(
	accumulators map[fkAccumulatorKey]*fkAccumulator,
	order *[]fkAccumulatorKey,
	tableName, constraintName, columnName, referencedTable, referencedColumn string,
) {
	key := fkAccumulatorKey{table: tableName, constraint: constraintName}
	acc, ok := accumulators[key]
	if !ok {
		acc = &fkAccumulator{
			tableName: tableName,
			fk: entity.FKInfo{
				ConstraintName: constraintName,
			},
		}
		accumulators[key] = acc
		*order = append(*order, key)
	}

	acc.fk.ColumnName = firstString(acc.fk.ColumnName, columnName)
	acc.fk.ReferencedTable = firstString(acc.fk.ReferencedTable, referencedTable)
	acc.fk.ReferencedColumn = firstString(acc.fk.ReferencedColumn, referencedColumn)
	acc.fk.Columns = append(acc.fk.Columns, columnName)
	acc.fk.ReferencedColumns = append(acc.fk.ReferencedColumns, referencedColumn)
}

func flushFKAccumulators(tableMap map[string]*entity.TableInfo, accumulators map[fkAccumulatorKey]*fkAccumulator, order []fkAccumulatorKey) {
	for _, key := range order {
		acc := accumulators[key]
		if table, ok := tableMap[acc.tableName]; ok {
			table.ForeignKeys = append(table.ForeignKeys, acc.fk)
		}
	}
}

func firstString(current, fallback string) string {
	if current != "" {
		return current
	}
	return fallback
}
