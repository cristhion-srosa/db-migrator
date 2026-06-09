package application

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"db-migrator/domain/entity"
	"db-migrator/domain/rule"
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

	errors := svc.ValidateTableMappings(mappings, origin, *NewSchemaService().BuildTargetSchemaDraft(target))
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

	errors := svc.ValidateTableMappings(mappings, origin, *NewSchemaService().BuildTargetSchemaDraft(target))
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

	errors := svc.ValidateTableMappings(mappings, origin, *NewSchemaService().BuildTargetSchemaDraft(target))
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

	errors := svc.ValidateTableMappings(mappings, origin, *NewSchemaService().BuildTargetSchemaDraft(target))
	require.Len(t, errors, 1)
	assert.Contains(t, errors[0], "conflicting rules")
}

func TestValidateTableMappings_InvalidTransformExpression(t *testing.T) {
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
					OriginColumn:        "status",
					TargetColumn:        "is_active",
					HasMismatch:         true,
					TransformExpression: "wat()",
				},
			},
		},
	}

	errors := svc.ValidateTableMappings(mappings, origin, *NewSchemaService().BuildTargetSchemaDraft(target))
	require.Len(t, errors, 1)
	assert.Contains(t, errors[0], "invalid transform expression")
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

func TestAutoMapColumns_TreatsEnumPairsAsCompatible(t *testing.T) {
	svc := NewMappingService()

	origin := entity.TableInfo{
		Columns: []entity.ColumnInfo{
			{Name: "status", DataType: "enum", EnumType: "users_status_enum"},
		},
	}
	target := entity.TableInfo{
		Columns: []entity.ColumnInfo{
			{Name: "status", DataType: "enum", EnumType: "users_status_enum"},
		},
	}

	mappings := svc.AutoMapColumns(origin, target)

	require.Len(t, mappings, 1)
	assert.False(t, mappings[0].HasMismatch)
}

func TestAutoMapColumnsFromDraft_UsesOriginNamesForNormalizedColumns(t *testing.T) {
	svc := NewMappingService()

	origin := entity.TableInfo{
		Columns: []entity.ColumnInfo{
			{
				Name:     "empresa_configuracao_form_tipo_id_empresa_configuracao_form_tipo",
				DataType: "int",
			},
		},
	}
	target := entity.TargetTableDraft{
		Columns: []entity.TargetColumnDraft{
			{
				Name:       "empresa_configuracao_form_tipo_id_empresa_configuracao_form_tip",
				OriginName: "empresa_configuracao_form_tipo_id_empresa_configuracao_form_tipo",
				DataType:   "integer",
			},
		},
	}

	mappings := svc.AutoMapColumnsFromDraft(origin, target)

	require.Len(t, mappings, 1)
	assert.Equal(t, "empresa_configuracao_form_tipo_id_empresa_configuracao_form_tipo", mappings[0].OriginColumn)
	assert.Equal(t, "empresa_configuracao_form_tipo_id_empresa_configuracao_form_tip", mappings[0].TargetColumn)
	assert.False(t, mappings[0].HasMismatch)
}

func TestAutoMapTables_MatchesByNormalizedName(t *testing.T) {
	svc := NewMappingService()

	origin := &entity.SchemaInfo{
		Tables: []entity.TableInfo{
			{Name: "empresa_user", Columns: []entity.ColumnInfo{{Name: "id", DataType: "int"}, {Name: "name", DataType: "varchar(100)"}}},
			{Name: "empresa_local", Columns: []entity.ColumnInfo{{Name: "id", DataType: "int"}}},
			{Name: "empresa_settings", Columns: []entity.ColumnInfo{{Name: "key", DataType: "varchar(50)"}}},
		},
	}
	target := &entity.SchemaInfo{
		Tables: []entity.TableInfo{
			{Name: "user", Columns: []entity.ColumnInfo{{Name: "id", DataType: "int4"}, {Name: "name", DataType: "varchar(100)"}}},
			{Name: "local", Columns: []entity.ColumnInfo{{Name: "id", DataType: "int4"}}},
			{Name: "orders", Columns: []entity.ColumnInfo{{Name: "id", DataType: "int4"}}},
		},
	}

	mappings := svc.AutoMapTables(origin, target)

	require.Len(t, mappings, 2)
	assert.Equal(t, "empresa_user", mappings[0].OriginTable)
	assert.Equal(t, "user", mappings[0].TargetTable)
	assert.True(t, len(mappings[0].ColumnMappings) > 0)

	assert.Equal(t, "empresa_local", mappings[1].OriginTable)
	assert.Equal(t, "local", mappings[1].TargetTable)
}

func TestAutoMapTables_TblPrefix(t *testing.T) {
	svc := NewMappingService()

	origin := &entity.SchemaInfo{
		Tables: []entity.TableInfo{
			{Name: "tbl_orders", Columns: []entity.ColumnInfo{{Name: "id", DataType: "int"}}},
		},
	}
	target := &entity.SchemaInfo{
		Tables: []entity.TableInfo{
			{Name: "orders", Columns: []entity.ColumnInfo{{Name: "id", DataType: "int4"}}},
		},
	}

	mappings := svc.AutoMapTables(origin, target)
	require.Len(t, mappings, 1)
	assert.Equal(t, "tbl_orders", mappings[0].OriginTable)
	assert.Equal(t, "orders", mappings[0].TargetTable)
}

func TestAutoMapTables_CaseInsensitive(t *testing.T) {
	svc := NewMappingService()

	origin := &entity.SchemaInfo{
		Tables: []entity.TableInfo{
			{Name: "Users", Columns: []entity.ColumnInfo{{Name: "id", DataType: "int"}}},
		},
	}
	target := &entity.SchemaInfo{
		Tables: []entity.TableInfo{
			{Name: "users", Columns: []entity.ColumnInfo{{Name: "id", DataType: "int4"}}},
		},
	}

	mappings := svc.AutoMapTables(origin, target)
	require.Len(t, mappings, 1)
}

func TestAutoMapTablesFromDraft_UsesOriginNamesForNormalizedTables(t *testing.T) {
	svc := NewMappingService()

	origin := &entity.SchemaInfo{
		Tables: []entity.TableInfo{
			{
				Name: "empresa_configuracao_form_tipo_referencia_extremamente_grande_para_postgres",
				Columns: []entity.ColumnInfo{
					{Name: "id", DataType: "int"},
				},
			},
		},
	}
	draft := entity.TargetSchemaDraft{
		Tables: []entity.TargetTableDraft{
			{
				Name:       "empresa_configuracao_form_tipo_referencia_extremamente_gran",
				OriginName: "empresa_configuracao_form_tipo_referencia_extremamente_grande_para_postgres",
				Columns: []entity.TargetColumnDraft{
					{Name: "id", OriginName: "id", DataType: "integer"},
				},
			},
		},
	}

	mappings := svc.AutoMapTablesFromDraft(origin, draft)

	require.Len(t, mappings, 1)
	assert.Equal(t, "empresa_configuracao_form_tipo_referencia_extremamente_grande_para_postgres", mappings[0].OriginTable)
	assert.Equal(t, "empresa_configuracao_form_tipo_referencia_extremamente_gran", mappings[0].TargetTable)
	require.Len(t, mappings[0].ColumnMappings, 1)
	assert.Equal(t, "id", mappings[0].ColumnMappings[0].TargetColumn)
}

func TestAutoMapTables_NoFalseMatches(t *testing.T) {
	svc := NewMappingService()

	origin := &entity.SchemaInfo{
		Tables: []entity.TableInfo{
			{Name: "alpha", Columns: []entity.ColumnInfo{{Name: "id", DataType: "int"}}},
		},
	}
	target := &entity.SchemaInfo{
		Tables: []entity.TableInfo{
			{Name: "beta", Columns: []entity.ColumnInfo{{Name: "id", DataType: "int4"}}},
		},
	}

	mappings := svc.AutoMapTables(origin, target)
	assert.Empty(t, mappings)
}

func TestSuggestTransformRules_StringToBool(t *testing.T) {
	svc := NewMappingService()

	rules := svc.SuggestTransformRules("varchar(10)", "boolean")
	require.Len(t, rules, 4)
	assert.Equal(t, "convert", rules[0].MatchType)
	assert.Equal(t, "regex", rules[1].MatchType)
	assert.Equal(t, `(?i)^(s|sim|yes|y|true|t|1)$`, rules[1].OriginValue)
	assert.Equal(t, "regex", rules[2].MatchType)
	assert.Equal(t, "default", rules[3].MatchType)
	assert.Equal(t, rule.TransformTargetValueNull, rules[3].TargetValue)
}

func TestSuggestTransformRules_ToInt(t *testing.T) {
	svc := NewMappingService()

	rules := svc.SuggestTransformRules("varchar(50)", "bigint")
	require.Len(t, rules, 2)
	assert.Equal(t, "convert", rules[0].MatchType)
	assert.Equal(t, "default", rules[1].MatchType)
	assert.Equal(t, rule.TransformTargetValueNull, rules[1].TargetValue)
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
