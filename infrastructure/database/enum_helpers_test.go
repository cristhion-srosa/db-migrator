package database

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"db-migrator/domain/entity"
)

func TestNormalizeMySQLColumnExtractsEnumMetadata(t *testing.T) {
	column, enumInfo := normalizeMySQLColumn("users", entity.ColumnInfo{
		Name:     "status",
		DataType: "enum('active','inactive')",
	})

	require.NotNil(t, enumInfo)
	assert.Equal(t, "enum", column.DataType)
	assert.Equal(t, "users_status_enum", column.EnumType)
	assert.Equal(t, entity.EnumInfo{
		Name:   "users_status_enum",
		Labels: []string{"active", "inactive"},
	}, *enumInfo)
}

func TestNormalizePostgresColumnPreservesEnumTypeName(t *testing.T) {
	column := normalizePostgresColumn(entity.ColumnInfo{
		Name:     "status",
		DataType: "USER-DEFINED",
	}, "order_status", map[string]entity.EnumInfo{
		"order_status": {
			Name:   "order_status",
			Labels: []string{"draft", "paid"},
		},
	})

	assert.Equal(t, "enum", column.DataType)
	assert.Equal(t, "order_status", column.EnumType)
}
