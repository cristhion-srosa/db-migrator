package application

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"db-migrator/domain/entity"
	"db-migrator/domain/port"
)

type schemaPlanDBStub struct {
	rowCounts map[string]int64
}

func (s *schemaPlanDBStub) Driver() string { return "postgres" }
func (s *schemaPlanDBStub) Connect(ctx context.Context, cfg entity.ConnectionConfig) error {
	return nil
}
func (s *schemaPlanDBStub) Close() error { return nil }
func (s *schemaPlanDBStub) IntrospectSchema(ctx context.Context) (*entity.SchemaInfo, error) {
	return nil, nil
}
func (s *schemaPlanDBStub) BeginBulkLoad(ctx context.Context, spec entity.BulkLoadSpec) (port.BulkLoadSession, error) {
	return &schemaPlanBulkStub{}, nil
}
func (s *schemaPlanDBStub) FetchRows(ctx context.Context, table string, req port.FetchRowsRequest) ([]map[string]interface{}, error) {
	return nil, nil
}
func (s *schemaPlanDBStub) InsertRow(ctx context.Context, table string, values map[string]interface{}, pkColumn string) (interface{}, error) {
	return nil, nil
}
func (s *schemaPlanDBStub) InsertBatch(ctx context.Context, table string, columns []string, rows [][]interface{}, pkColumn string, skipDuplicates bool) ([]interface{}, error) {
	return nil, nil
}
func (s *schemaPlanDBStub) GetRowCount(ctx context.Context, table string) (int64, error) {
	return s.rowCounts[table], nil
}
func (s *schemaPlanDBStub) CountWhere(ctx context.Context, table, condition string) (int64, error) {
	return 0, nil
}
func (s *schemaPlanDBStub) CountDuplicatesAcrossTables(ctx context.Context, table1 string, cols1 []string, table2 string, cols2 []string) (int64, error) {
	return 0, nil
}
func (s *schemaPlanDBStub) DisableFKChecks(ctx context.Context) error { return nil }
func (s *schemaPlanDBStub) EnableFKChecks(ctx context.Context) error  { return nil }
func (s *schemaPlanDBStub) BeginTx(ctx context.Context) error         { return nil }
func (s *schemaPlanDBStub) CommitTx(ctx context.Context) error        { return nil }
func (s *schemaPlanDBStub) RollbackTx(ctx context.Context) error      { return nil }
func (s *schemaPlanDBStub) ApplySchemaPlan(ctx context.Context, plan entity.SchemaChangePlan) error {
	return nil
}
func (s *schemaPlanDBStub) RollbackSchemaPlan(ctx context.Context, plan entity.SchemaChangePlan) error {
	return nil
}
func (s *schemaPlanDBStub) RenderSchemaPlan(live *entity.SchemaInfo, draft entity.TargetSchemaDraft, plan entity.SchemaChangePlan) (entity.SchemaChangePlan, error) {
	return plan, nil
}

type schemaPlanBulkStub struct{}

func (s *schemaPlanBulkStub) StageRows(ctx context.Context, rows []entity.StagedRow) error {
	return nil
}

func (s *schemaPlanBulkStub) Commit(ctx context.Context) (entity.BulkLoadResult, error) {
	return entity.BulkLoadResult{}, nil
}

func (s *schemaPlanBulkStub) Abort(ctx context.Context) error {
	return nil
}

func TestSchemaServiceCloneOriginTableMapsCrossDriverTypes(t *testing.T) {
	svc := NewSchemaService()

	table := svc.CloneOriginTable(entity.TableInfo{
		Name:              "users",
		PrimaryKey:        []string{"id"},
		UniqueConstraints: []entity.UniqueConstraint{{ConstraintName: "users_email_key", Columns: []string{"email"}}},
		Columns: []entity.ColumnInfo{
			{Name: "id", DataType: "int"},
			{Name: "flag", DataType: "tinyint(1)"},
			{Name: "email", DataType: "varchar(255)"},
			{Name: "payload", DataType: "json"},
		},
	}, "mysql", "postgres")

	require.Len(t, table.Columns, 4)
	assert.Equal(t, "integer", table.Columns[0].DataType)
	assert.Equal(t, "boolean", table.Columns[1].DataType)
	assert.Equal(t, "character varying(255)", table.Columns[2].DataType)
	assert.Equal(t, "jsonb", table.Columns[3].DataType)
	assert.Equal(t, "users_pkey", table.PrimaryKeyName)
	assert.Equal(t, "users_email_key", table.UniqueConstraints[0].Name)
}

func TestSchemaServiceCloneOriginTableMapsMySQLAutoIncrementPrimaryKeysToPostgresSerial(t *testing.T) {
	svc := NewSchemaService()

	table := svc.CloneOriginTable(entity.TableInfo{
		Name:       "users",
		PrimaryKey: []string{"id"},
		Columns: []entity.ColumnInfo{
			{Name: "id", DataType: "bigint", IsPrimaryKey: true, IsAutoIncrement: true},
		},
	}, "mysql", "postgres")

	require.Len(t, table.Columns, 1)
	assert.Equal(t, "bigserial", table.Columns[0].DataType)
	assert.True(t, table.Columns[0].AutoIncrement)
}

func TestSchemaServiceCloneOriginTableMapsPostgresAutoIncrementPrimaryKeysToMySQLAutoIncrement(t *testing.T) {
	svc := NewSchemaService()

	table := svc.CloneOriginTable(entity.TableInfo{
		Name:       "users",
		PrimaryKey: []string{"id"},
		Columns: []entity.ColumnInfo{
			{Name: "id", DataType: "bigint", IsPrimaryKey: true, IsAutoIncrement: true},
		},
	}, "postgres", "mysql")

	require.Len(t, table.Columns, 1)
	assert.Equal(t, "bigint", table.Columns[0].DataType)
	assert.True(t, table.Columns[0].AutoIncrement)
}

func TestSchemaServiceCloneOriginTableNormalizesMySQLBooleanDefaultsForPostgres(t *testing.T) {
	svc := NewSchemaService()
	falseDefault := "0"
	trueDefault := "1"

	table := svc.CloneOriginTable(entity.TableInfo{
		Name: "feature_flags",
		Columns: []entity.ColumnInfo{
			{Name: "is_enabled", DataType: "tinyint(1)", DefaultValue: &falseDefault},
			{Name: "is_locked", DataType: "tinyint(1)", DefaultValue: &trueDefault},
		},
	}, "mysql", "postgres")

	require.Len(t, table.Columns, 2)
	require.NotNil(t, table.Columns[0].DefaultValue)
	require.NotNil(t, table.Columns[1].DefaultValue)
	assert.Equal(t, "boolean", table.Columns[0].DataType)
	assert.Equal(t, "false", *table.Columns[0].DefaultValue)
	assert.Equal(t, "boolean", table.Columns[1].DataType)
	assert.Equal(t, "true", *table.Columns[1].DefaultValue)
}

func TestSchemaServiceCreateTargetTableFromOriginCarriesEnumsIntoDraft(t *testing.T) {
	svc := NewSchemaService()

	origin := &entity.SchemaInfo{
		Tables: []entity.TableInfo{{
			Name: "orders",
			Columns: []entity.ColumnInfo{
				{Name: "id", DataType: "int"},
				{Name: "status", DataType: "enum", EnumType: "orders_status_enum"},
			},
		}},
		Enums: []entity.EnumInfo{{
			Name:   "orders_status_enum",
			Labels: []string{"draft", "paid"},
		}},
	}

	result, err := svc.CreateTargetTableFromOrigin(origin, entity.TargetSchemaDraft{}, "orders", "mysql", "postgres")
	require.NoError(t, err)
	require.Len(t, result.Draft.Tables, 1)
	require.Len(t, result.Draft.Enums, 1)
	assert.Equal(t, "enum", result.Table.Columns[1].DataType)
	assert.Equal(t, "orders_status_enum", result.Table.Columns[1].EnumType)
	assert.Equal(t, []string{"draft", "paid"}, result.Draft.Enums[0].Labels)
}

func TestSchemaServiceAutoCreateSameNameTablesNormalizesLongPostgresIdentifiers(t *testing.T) {
	svc := NewSchemaService()

	originTableName := "empresa_configuracao_form_tipo_referencia_extremamente_grande_para_postgres"
	originColumnName := "empresa_configuracao_form_tipo_id_empresa_configuracao_form_tipo"
	origin := &entity.SchemaInfo{
		Tables: []entity.TableInfo{{
			Name:       originTableName,
			PrimaryKey: []string{"id"},
			Columns: []entity.ColumnInfo{
				{Name: "id", DataType: "int", IsPrimaryKey: true},
				{Name: originColumnName, DataType: "int"},
			},
		}},
	}

	result := svc.AutoCreateSameNameTables(origin, entity.TargetSchemaDraft{}, nil, "mysql", "postgres")

	require.Len(t, result.Draft.Tables, 1)
	require.Len(t, result.CreatedMappings, 1)
	cloned := result.Draft.Tables[0]
	assert.Equal(t, originTableName, cloned.OriginName)
	assert.LessOrEqual(t, len(cloned.Name), 63)
	assert.NotEqual(t, originTableName, cloned.Name)

	require.Len(t, cloned.Columns, 2)
	assert.Equal(t, originColumnName, cloned.Columns[1].OriginName)
	assert.LessOrEqual(t, len(cloned.Columns[1].Name), 63)
	assert.NotEqual(t, originColumnName, cloned.Columns[1].Name)

	var columnMapping entity.ColumnMapping
	found := false
	for _, cm := range result.CreatedMappings[0].ColumnMappings {
		if cm.OriginColumn == originColumnName {
			columnMapping = cm
			found = true
			break
		}
	}
	require.True(t, found)
	assert.Equal(t, cloned.Columns[1].Name, columnMapping.TargetColumn)
}

func TestSchemaServiceCreateTargetTableFromOriginRemapsForeignKeysToNormalizedTargetNames(t *testing.T) {
	svc := NewSchemaService()

	parentName := "empresa_configuracao_form_tipo_referencia_extremamente_grande_para_postgres"
	originSchema := &entity.SchemaInfo{
		Tables: []entity.TableInfo{
			{
				Name:       parentName,
				PrimaryKey: []string{"id"},
				Columns: []entity.ColumnInfo{
					{Name: "id", DataType: "int", IsPrimaryKey: true},
				},
			},
			{
				Name:       "empresa_configuracao_form",
				PrimaryKey: []string{"id"},
				Columns: []entity.ColumnInfo{
					{Name: "id", DataType: "int", IsPrimaryKey: true},
					{Name: "parent_id", DataType: "int"},
				},
				ForeignKeys: []entity.FKInfo{{
					ConstraintName:   "empresa_configuracao_form_parent_id_fkey",
					ColumnName:       "parent_id",
					ReferencedTable:  parentName,
					ReferencedColumn: "id",
				}},
			},
		},
	}

	child := svc.CloneOriginTable(originSchema.Tables[1], "mysql", "postgres")
	draft := entity.TargetSchemaDraft{
		Tables: []entity.TargetTableDraft{child},
	}

	result, err := svc.CreateTargetTableFromOrigin(originSchema, draft, parentName, "mysql", "postgres")
	require.NoError(t, err)
	require.Len(t, result.Draft.Tables, 2)
	assert.LessOrEqual(t, len(result.Table.Name), 63)
	assert.NotEqual(t, parentName, result.Table.Name)

	var updatedChild entity.TargetTableDraft
	found := false
	for _, table := range result.Draft.Tables {
		if table.OriginName == "empresa_configuracao_form" {
			updatedChild = table
			found = true
			break
		}
	}
	require.True(t, found)
	require.Len(t, updatedChild.ForeignKeys, 1)
	assert.Equal(t, result.Table.Name, updatedChild.ForeignKeys[0].ReferencedTable)
}

func TestSchemaServiceAutoCreateSameNameTablesMapsPostgresEnumsToMySQLNativeEnums(t *testing.T) {
	svc := NewSchemaService()

	origin := &entity.SchemaInfo{
		Tables: []entity.TableInfo{{
			Name: "orders",
			Columns: []entity.ColumnInfo{
				{Name: "status", DataType: "enum", EnumType: "order_status"},
			},
		}},
		Enums: []entity.EnumInfo{{
			Name:   "order_status",
			Labels: []string{"draft", "paid"},
		}},
	}

	result := svc.AutoCreateSameNameTables(origin, entity.TargetSchemaDraft{}, nil, "postgres", "mysql")
	require.Len(t, result.Draft.Tables, 1)
	require.Len(t, result.Draft.Enums, 1)
	assert.Equal(t, "enum", result.Draft.Tables[0].Columns[0].DataType)
	assert.Equal(t, "orders_status_enum", result.Draft.Tables[0].Columns[0].EnumType)
	assert.Equal(t, []string{"draft", "paid"}, result.Draft.Enums[0].Labels)
}

func TestSchemaServiceAutoCreateSameNameTablesSkipsMappedAndExistingDraftTables(t *testing.T) {
	svc := NewSchemaService()

	origin := &entity.SchemaInfo{
		Tables: []entity.TableInfo{
			{Name: "users", Columns: []entity.ColumnInfo{{Name: "id", DataType: "int"}}},
			{Name: "orders", Columns: []entity.ColumnInfo{{Name: "id", DataType: "int"}, {Name: "status", DataType: "enum", EnumType: "orders_status_enum"}}},
			{Name: "audit_log", Columns: []entity.ColumnInfo{{Name: "id", DataType: "int"}}},
		},
		Enums: []entity.EnumInfo{{
			Name:   "orders_status_enum",
			Labels: []string{"draft", "paid"},
		}},
	}
	draft := entity.TargetSchemaDraft{
		Tables: []entity.TargetTableDraft{{
			Name: "audit_log",
			Columns: []entity.TargetColumnDraft{
				{Name: "id", DataType: "integer"},
			},
		}},
	}

	result := svc.AutoCreateSameNameTables(origin, draft, []entity.TableMapping{{
		OriginTable: "users",
		TargetTable: "users_copy",
	}}, "mysql", "postgres")

	require.Len(t, result.CreatedTables, 1)
	assert.Equal(t, []string{"orders"}, result.CreatedTables)
	assert.ElementsMatch(t, []string{"users", "audit_log"}, result.SkippedTables)
	require.Len(t, result.CreatedMappings, 1)
	assert.Equal(t, "orders", result.CreatedMappings[0].OriginTable)
	assert.Equal(t, "orders", result.CreatedMappings[0].TargetTable)
	assert.Equal(t, "status", result.CreatedMappings[0].ColumnMappings[1].TargetColumn)
	require.Len(t, result.Draft.Enums, 1)
	assert.Equal(t, "orders_status_enum", result.Draft.Enums[0].Name)
}

func TestSchemaServiceBuildChangePlanDefersForeignKeysForNewTables(t *testing.T) {
	svc := NewSchemaService()
	target := &schemaPlanDBStub{rowCounts: map[string]int64{}}

	plan, err := svc.BuildChangePlan(context.Background(), &entity.SchemaInfo{}, entity.TargetSchemaDraft{
		Tables: []entity.TargetTableDraft{
			{
				Name: "users",
				Columns: []entity.TargetColumnDraft{
					{Name: "id", DataType: "integer", IsNullable: false},
				},
			},
			{
				Name: "orders",
				Columns: []entity.TargetColumnDraft{
					{Name: "id", DataType: "integer", IsNullable: false},
					{Name: "user_id", DataType: "integer", IsNullable: false},
				},
				ForeignKeys: []entity.TargetFKDraft{{
					Name:             "orders_user_id_fkey",
					ColumnName:       "user_id",
					ReferencedTable:  "users",
					ReferencedColumn: "id",
				}},
			},
		},
	}, target)
	require.NoError(t, err)
	require.False(t, plan.Blocked)

	require.Len(t, plan.Operations, 3)
	assert.Equal(t, "create_table", plan.Operations[0].Type)
	assert.Equal(t, "create_table", plan.Operations[1].Type)
	assert.Equal(t, "add_foreign_key", plan.Operations[2].Type)
}

func TestSchemaServiceBuildChangePlanSynthesizesPseudoForeignKeyConstraintWhenEnabled(t *testing.T) {
	svc := NewSchemaService()
	target := &schemaPlanDBStub{rowCounts: map[string]int64{}}

	plan, err := svc.BuildChangePlan(context.Background(), &entity.SchemaInfo{}, entity.TargetSchemaDraft{
		Tables: []entity.TargetTableDraft{
			{
				Name:       "customers",
				PrimaryKey: []string{"id"},
				Columns: []entity.TargetColumnDraft{
					{Name: "id", DataType: "uuid", IsNullable: false, IsPrimaryKey: true},
				},
			},
			{
				Name: "orders",
				Columns: []entity.TargetColumnDraft{
					{Name: "customer_id", DataType: "uuid", IsNullable: true},
				},
				PseudoForeignKeys: []entity.TargetPseudoFKDraft{{
					Name:                 "orders_customer_pseudo_fk",
					Columns:              []string{"customer_id"},
					ReferencedTable:      "customers",
					OnMissingAction:      entity.PseudoFKOnMissingSetNull,
					CreateRealConstraint: true,
				}},
			},
		},
	}, target)
	require.NoError(t, err)
	require.False(t, plan.Blocked)

	require.Len(t, plan.Operations, 3)
	assert.Equal(t, "add_foreign_key", plan.Operations[2].Type)
	assert.Contains(t, plan.Operations[2].Details, "derived from pseudo foreign key")
}

func TestSchemaServiceBuildChangePlanSkipsPseudoForeignKeyConstraintWhenDisabled(t *testing.T) {
	svc := NewSchemaService()
	target := &schemaPlanDBStub{rowCounts: map[string]int64{}}

	plan, err := svc.BuildChangePlan(context.Background(), &entity.SchemaInfo{}, entity.TargetSchemaDraft{
		Tables: []entity.TargetTableDraft{
			{
				Name:       "customers",
				PrimaryKey: []string{"id"},
				Columns: []entity.TargetColumnDraft{
					{Name: "id", DataType: "uuid", IsNullable: false, IsPrimaryKey: true},
				},
			},
			{
				Name: "orders",
				Columns: []entity.TargetColumnDraft{
					{Name: "customer_id", DataType: "uuid", IsNullable: true},
				},
				PseudoForeignKeys: []entity.TargetPseudoFKDraft{{
					Name:            "orders_customer_pseudo_fk",
					Columns:         []string{"customer_id"},
					ReferencedTable: "customers",
					OnMissingAction: entity.PseudoFKOnMissingKeepOld,
				}},
			},
		},
	}, target)
	require.NoError(t, err)
	require.False(t, plan.Blocked)

	require.Len(t, plan.Operations, 2)
	assert.Equal(t, "create_table", plan.Operations[0].Type)
	assert.Equal(t, "create_table", plan.Operations[1].Type)
}

func TestSchemaServiceBuildChangePlanCreatesEnumsBeforeTablesForPostgres(t *testing.T) {
	svc := NewSchemaService()
	target := &schemaPlanDBStub{rowCounts: map[string]int64{}}

	plan, err := svc.BuildChangePlan(context.Background(), &entity.SchemaInfo{}, entity.TargetSchemaDraft{
		Enums: []entity.EnumInfo{{
			Name:   "orders_status_enum",
			Labels: []string{"draft", "paid"},
		}},
		Tables: []entity.TargetTableDraft{{
			Name: "orders",
			Columns: []entity.TargetColumnDraft{
				{Name: "status", DataType: "enum", EnumType: "orders_status_enum", IsNullable: false},
			},
		}},
	}, target)
	require.NoError(t, err)
	require.False(t, plan.Blocked)
	require.Len(t, plan.Operations, 2)
	assert.Equal(t, "create_enum", plan.Operations[0].Type)
	assert.Equal(t, "create_table", plan.Operations[1].Type)
}

func TestSchemaServiceBuildChangePlanTreatsRenamesAsRenames(t *testing.T) {
	svc := NewSchemaService()
	target := &schemaPlanDBStub{rowCounts: map[string]int64{}}

	live := &entity.SchemaInfo{
		Tables: []entity.TableInfo{
			{
				Name:           "users",
				PrimaryKeyName: "users_pkey",
				PrimaryKey:     []string{"id"},
				Columns: []entity.ColumnInfo{
					{Name: "id", DataType: "integer", IsPrimaryKey: true},
					{Name: "email", DataType: "text"},
				},
				UniqueConstraints: []entity.UniqueConstraint{
					{ConstraintName: "users_email_key", Columns: []string{"email"}},
				},
			},
			{
				Name: "orders",
				Columns: []entity.ColumnInfo{
					{Name: "user_id", DataType: "integer"},
				},
				ForeignKeys: []entity.FKInfo{
					{
						ConstraintName:   "orders_user_id_fkey",
						ColumnName:       "user_id",
						ReferencedTable:  "users",
						ReferencedColumn: "id",
					},
				},
			},
		},
	}

	draft := entity.TargetSchemaDraft{
		Tables: []entity.TargetTableDraft{
			{
				Name:               "app_users",
				LiveName:           "users",
				PrimaryKeyName:     "users_pkey",
				LivePrimaryKeyName: "users_pkey",
				PrimaryKey:         []string{"user_id"},
				Columns: []entity.TargetColumnDraft{
					{Name: "user_id", LiveName: "id", DataType: "integer", IsPrimaryKey: true},
					{Name: "email", LiveName: "email", DataType: "text"},
				},
				UniqueConstraints: []entity.TargetUniqueConstraintDraft{
					{Name: "users_email_key", LiveName: "users_email_key", Columns: []string{"email"}},
				},
			},
			{
				Name:     "orders",
				LiveName: "orders",
				Columns:  []entity.TargetColumnDraft{{Name: "user_id", LiveName: "user_id", DataType: "integer"}},
				ForeignKeys: []entity.TargetFKDraft{{
					Name:             "orders_user_id_fkey",
					LiveName:         "orders_user_id_fkey",
					ColumnName:       "user_id",
					ReferencedTable:  "app_users",
					ReferencedColumn: "user_id",
				}},
			},
		},
	}

	plan, err := svc.BuildChangePlan(context.Background(), live, draft, target)
	require.NoError(t, err)
	require.False(t, plan.Blocked)

	var opTypes []string
	for _, op := range plan.Operations {
		opTypes = append(opTypes, op.Type)
	}

	assert.Equal(t, []string{"rename_table", "rename_column"}, opTypes)
}

func TestSchemaServiceBuildTargetSchemaDraftPreservesCompositeForeignKeys(t *testing.T) {
	svc := NewSchemaService()

	draft := svc.BuildTargetSchemaDraft(&entity.SchemaInfo{
		Tables: []entity.TableInfo{{
			Name: "usuario_aplicativo_assinatura",
			ForeignKeys: []entity.FKInfo{{
				ConstraintName:    "usuario_aplicativo_assinatura_aplicativo_empresa_fkey",
				Columns:           []string{"aplicativo_id_aplicativo", "empresa_assinatura_id_empresa_assinatura"},
				ColumnName:        "aplicativo_id_aplicativo",
				ReferencedTable:   "aplicativo_empresa_assinatura",
				ReferencedColumns: []string{"aplicativo_id_aplicativo", "empresa_assinatura_id_empresa_assinatura"},
				ReferencedColumn:  "aplicativo_id_aplicativo",
			}},
		}},
	})

	require.Len(t, draft.Tables, 1)
	require.Len(t, draft.Tables[0].ForeignKeys, 1)
	assert.Equal(t, []string{"aplicativo_id_aplicativo", "empresa_assinatura_id_empresa_assinatura"}, draft.Tables[0].ForeignKeys[0].Columns)
	assert.Equal(t, []string{"aplicativo_id_aplicativo", "empresa_assinatura_id_empresa_assinatura"}, draft.Tables[0].ForeignKeys[0].ReferencedColumns)
}

func TestSchemaServiceBuildChangePlanBlocksRiskyChangesOnNonEmptyTables(t *testing.T) {
	svc := NewSchemaService()
	target := &schemaPlanDBStub{rowCounts: map[string]int64{"users": 12}}

	live := &entity.SchemaInfo{
		Tables: []entity.TableInfo{{
			Name:       "users",
			Columns:    []entity.ColumnInfo{{Name: "status", DataType: "text", IsNullable: true}},
			PrimaryKey: []string{},
		}},
	}
	draft := entity.TargetSchemaDraft{
		Tables: []entity.TargetTableDraft{{
			Name:     "users",
			LiveName: "users",
			Columns: []entity.TargetColumnDraft{
				{Name: "status", LiveName: "status", DataType: "boolean", IsNullable: false},
			},
		}},
	}

	plan, err := svc.BuildChangePlan(context.Background(), live, draft, target)
	require.NoError(t, err)
	require.True(t, plan.Blocked)
	require.NotEmpty(t, plan.Warnings)
	assert.Contains(t, plan.Warnings[0].Message, "non-empty target table users")
}

func TestSchemaServiceTargetColumnTypeOptionsAreDriverSpecific(t *testing.T) {
	svc := NewSchemaService()

	mysqlOptions := svc.TargetColumnTypeOptions("mysql")
	postgresOptions := svc.TargetColumnTypeOptions("postgres")

	require.NotEmpty(t, mysqlOptions)
	require.NotEmpty(t, postgresOptions)
	assert.Contains(t, mysqlOptions, entity.ColumnTypeOption{Value: "datetime", Label: "datetime", Detail: "date/time"})
	assert.NotContains(t, mysqlOptions, entity.ColumnTypeOption{Value: "jsonb", Label: "jsonb", Detail: "json"})
	assert.Contains(t, postgresOptions, entity.ColumnTypeOption{Value: "jsonb", Label: "jsonb", Detail: "json"})
	assert.NotContains(t, postgresOptions, entity.ColumnTypeOption{Value: "datetime", Label: "datetime", Detail: "date/time"})
}

func TestSchemaServiceBuildChangePlanCarriesUUIDGenerationStrategies(t *testing.T) {
	svc := NewSchemaService()
	target := &schemaPlanDBStub{rowCounts: map[string]int64{}}

	plan, err := svc.BuildChangePlan(context.Background(), &entity.SchemaInfo{}, entity.TargetSchemaDraft{
		Tables: []entity.TargetTableDraft{{
			Name:       "users",
			PrimaryKey: []string{"id"},
			Columns: []entity.TargetColumnDraft{
				{Name: "id", DataType: "uuid", IsPrimaryKey: true, GenerationStrategy: "uuidv4"},
			},
		}},
	}, target)
	require.NoError(t, err)
	require.Len(t, plan.ColumnGeneration, 1)
	assert.Equal(t, entity.ColumnGenerationStrategy{
		Table:    "users",
		Column:   "id",
		Strategy: "uuidv4",
	}, plan.ColumnGeneration[0])
}

func TestSchemaServiceBuildChangePlanBlocksUUIDDatabaseDefaultWithoutDefaultExpression(t *testing.T) {
	svc := NewSchemaService()
	target := &schemaPlanDBStub{rowCounts: map[string]int64{}}

	plan, err := svc.BuildChangePlan(context.Background(), &entity.SchemaInfo{}, entity.TargetSchemaDraft{
		Tables: []entity.TargetTableDraft{{
			Name:       "users",
			PrimaryKey: []string{"id"},
			Columns: []entity.TargetColumnDraft{
				{Name: "id", DataType: "uuid", IsPrimaryKey: true, GenerationStrategy: "database_default"},
			},
		}},
	}, target)
	require.NoError(t, err)
	require.True(t, plan.Blocked)
	require.NotEmpty(t, plan.Warnings)
	assert.Contains(t, plan.Warnings[0].Message, "database default UUID generation")
}

func TestMapTypeForTargetReportsUnsupportedCrossDriverType(t *testing.T) {
	mapped, issue := mapTypeForTarget("enum('a','b')", "mysql", "postgres")
	assert.Empty(t, mapped)
	assert.Contains(t, issue, "unsupported")
}
