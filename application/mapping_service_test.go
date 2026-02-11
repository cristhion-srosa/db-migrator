package application

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"go-db-migrator/domain/entity"
)

func TestValidateTableMappings_Valid(t *testing.T) {
	svc := NewMappingService()

	origin := &entity.SchemaInfo{
		Tables: []entity.TableInfo{
			{Name: "users", Columns: []entity.ColumnInfo{{Name: "id"}, {Name: "name"}}},
		},
	}
	target := &entity.SchemaInfo{
		Tables: []entity.TableInfo{
			{Name: "t_users", Columns: []entity.ColumnInfo{{Name: "id"}, {Name: "full_name"}}},
		},
	}

	mappings := []entity.TableMapping{
		{
			OriginTable: "users",
			TargetTable: "t_users",
			ColumnMappings: []entity.ColumnMapping{
				{OriginColumn: "id", TargetColumn: "id"},
				{OriginColumn: "name", TargetColumn: "full_name"},
			},
		},
	}

	errors := svc.ValidateTableMappings(mappings, origin, target)
	assert.Empty(t, errors)
}

func TestValidateTableMappings_MissingOriginTable(t *testing.T) {
	svc := NewMappingService()

	origin := &entity.SchemaInfo{Tables: []entity.TableInfo{}}
	target := &entity.SchemaInfo{
		Tables: []entity.TableInfo{{Name: "t_users", Columns: []entity.ColumnInfo{{Name: "id"}}}},
	}

	mappings := []entity.TableMapping{
		{
			OriginTable: "nonexistent",
			TargetTable: "t_users",
			ColumnMappings: []entity.ColumnMapping{
				{OriginColumn: "id", TargetColumn: "id"},
			},
		},
	}

	errors := svc.ValidateTableMappings(mappings, origin, target)
	require.Len(t, errors, 2)
	assert.Contains(t, errors[0], "origin table 'nonexistent' does not exist")
}

func TestValidateTableMappings_MismatchWithoutRules(t *testing.T) {
	svc := NewMappingService()

	origin := &entity.SchemaInfo{
		Tables: []entity.TableInfo{
			{Name: "users", Columns: []entity.ColumnInfo{{Name: "status"}}},
		},
	}
	target := &entity.SchemaInfo{
		Tables: []entity.TableInfo{
			{Name: "t_users", Columns: []entity.ColumnInfo{{Name: "is_active"}}},
		},
	}

	mappings := []entity.TableMapping{
		{
			OriginTable: "users",
			TargetTable: "t_users",
			ColumnMappings: []entity.ColumnMapping{
				{OriginColumn: "status", TargetColumn: "is_active", HasMismatch: true},
			},
		},
	}

	errors := svc.ValidateTableMappings(mappings, origin, target)
	require.Len(t, errors, 1)
	assert.Contains(t, errors[0], "no transform rules")
}

func TestValidateTableMappings_ConflictingRules(t *testing.T) {
	svc := NewMappingService()

	origin := &entity.SchemaInfo{
		Tables: []entity.TableInfo{
			{Name: "users", Columns: []entity.ColumnInfo{{Name: "status"}}},
		},
	}
	target := &entity.SchemaInfo{
		Tables: []entity.TableInfo{
			{Name: "t_users", Columns: []entity.ColumnInfo{{Name: "is_active"}}},
		},
	}

	mappings := []entity.TableMapping{
		{
			OriginTable: "users",
			TargetTable: "t_users",
			ColumnMappings: []entity.ColumnMapping{
				{
					OriginColumn: "status",
					TargetColumn: "is_active",
					HasMismatch:  true,
					TransformRules: []entity.TransformRule{
						{MatchType: "exact", OriginValue: "yes", TargetValue: "true"},
						{MatchType: "exact", OriginValue: "yes", TargetValue: "false"},
					},
				},
			},
		},
	}

	errors := svc.ValidateTableMappings(mappings, origin, target)
	require.Len(t, errors, 1)
	assert.Contains(t, errors[0], "conflicting rules")
}

func TestAutoMapColumns(t *testing.T) {
	svc := NewMappingService()

	origin := entity.TableInfo{
		Columns: []entity.ColumnInfo{
			{Name: "id", DataType: "int"},
			{Name: "name", DataType: "varchar(255)"},
			{Name: "extra", DataType: "text"},
		},
	}
	target := entity.TableInfo{
		Columns: []entity.ColumnInfo{
			{Name: "id", DataType: "int4"},
			{Name: "Name", DataType: "character varying(255)"},
			{Name: "created_at", DataType: "timestamp"},
		},
	}

	mappings := svc.AutoMapColumns(origin, target)

	require.Len(t, mappings, 2)
	assert.Equal(t, "id", mappings[0].OriginColumn)
	assert.Equal(t, "id", mappings[0].TargetColumn)
	assert.False(t, mappings[0].HasMismatch)

	assert.Equal(t, "name", mappings[1].OriginColumn)
	assert.Equal(t, "Name", mappings[1].TargetColumn)
	assert.False(t, mappings[1].HasMismatch)
}

func TestAutoMapColumns_WithMismatch(t *testing.T) {
	svc := NewMappingService()

	origin := entity.TableInfo{
		Columns: []entity.ColumnInfo{
			{Name: "status", DataType: "varchar(10)"},
		},
	}
	target := entity.TableInfo{
		Columns: []entity.ColumnInfo{
			{Name: "status", DataType: "boolean"},
		},
	}

	mappings := svc.AutoMapColumns(origin, target)

	require.Len(t, mappings, 1)
	assert.True(t, mappings[0].HasMismatch)
}

func TestDetectTypeMismatches(t *testing.T) {
	svc := NewMappingService()

	mapping := entity.TableMapping{
		ColumnMappings: []entity.ColumnMapping{
			{OriginColumn: "id", TargetColumn: "id", OriginType: "int", TargetType: "int4"},
			{OriginColumn: "status", TargetColumn: "is_active", OriginType: "varchar(10)", TargetType: "boolean"},
			{OriginColumn: "name", TargetColumn: "name", OriginType: "varchar(255)", TargetType: "character varying(255)"},
		},
	}

	mismatched := svc.DetectTypeMismatches(mapping)

	require.Len(t, mismatched, 1)
	assert.Equal(t, "status", mismatched[0].OriginColumn)
	assert.True(t, mismatched[0].HasMismatch)
}
