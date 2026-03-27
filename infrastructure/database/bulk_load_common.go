package database

import (
	"database/sql"
	"fmt"
	"time"

	"db-migrator/domain/entity"
)

const (
	bulkStageIDColumn       = "__stage_id"
	bulkOriginPKTokenColumn = "__origin_pk_token"
)

func newTempTableName(prefix string) string {
	return fmt.Sprintf("%s_%d", prefix, time.Now().UnixNano())
}

func findTableColumn(table entity.TableInfo, name string) (entity.ColumnInfo, bool) {
	for _, column := range table.Columns {
		if column.Name == name {
			return column, true
		}
	}
	return entity.ColumnInfo{}, false
}

func mergeColumnsForSpec(spec entity.BulkLoadSpec) []string {
	columns := append([]string(nil), spec.TargetColumns...)
	if spec.PKGenerationMode == entity.BulkLoadPKGenerationDatabaseDefault && spec.TargetPKColumn != "" {
		for _, column := range columns {
			if column == spec.TargetPKColumn {
				return columns
			}
		}
		columns = append(columns, spec.TargetPKColumn)
	}
	return columns
}

func normalizeSQLValue(value interface{}) interface{} {
	switch typed := value.(type) {
	case []byte:
		return string(typed)
	default:
		return typed
	}
}

func scanResolvedMappings(rows *sql.Rows, pkColumnCount int) ([]entity.BulkLoadResolvedID, error) {
	var mappings []entity.BulkLoadResolvedID
	for rows.Next() {
		tokenHolder := sql.NullString{}
		rawValues := make([]interface{}, pkColumnCount)
		scanTargets := make([]interface{}, 0, pkColumnCount+1)
		scanTargets = append(scanTargets, &tokenHolder)
		for i := range rawValues {
			scanTargets = append(scanTargets, &rawValues[i])
		}
		if err := rows.Scan(scanTargets...); err != nil {
			return nil, err
		}

		resolved := entity.BulkLoadResolvedID{}
		if tokenHolder.Valid {
			resolved.OriginPKToken = tokenHolder.String
		}
		switch pkColumnCount {
		case 0:
			resolved.TargetPK = nil
		case 1:
			resolved.TargetPK = normalizeSQLValue(rawValues[0])
		default:
			composite := make([]interface{}, pkColumnCount)
			for i := range rawValues {
				composite[i] = normalizeSQLValue(rawValues[i])
			}
			resolved.TargetPK = composite
		}
		mappings = append(mappings, resolved)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return mappings, nil
}
