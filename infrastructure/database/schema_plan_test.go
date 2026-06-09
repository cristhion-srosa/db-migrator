package database

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"db-migrator/domain/entity"
)

func TestPostgresRenderSchemaPlanIncludesOrderedRollback(t *testing.T) {
	adapter := &PostgresAdapter{}
	live := &entity.SchemaInfo{
		Tables: []entity.TableInfo{{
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
		}},
	}
	draft := entity.TargetSchemaDraft{
		Tables: []entity.TargetTableDraft{{
			Name:               "app_users",
			LiveName:           "users",
			PrimaryKeyName:     "users_pkey",
			LivePrimaryKeyName: "users_pkey",
			PrimaryKey:         []string{"user_id"},
			Columns: []entity.TargetColumnDraft{
				{Name: "user_id", LiveName: "id", DataType: "integer", IsPrimaryKey: true},
				{Name: "email_address", LiveName: "email", DataType: "text"},
			},
			UniqueConstraints: []entity.TargetUniqueConstraintDraft{
				{Name: "app_users_email_key", LiveName: "users_email_key", Columns: []string{"email_address"}},
			},
		}},
	}
	plan := entity.SchemaChangePlan{
		Operations: []entity.SchemaOperation{
			{Type: "rename_table", Table: "app_users", LiveTable: "users"},
			{Type: "rename_column", Table: "app_users", LiveTable: "users", Column: "user_id", LiveColumn: "id"},
			{Type: "rename_column", Table: "app_users", LiveTable: "users", Column: "email_address", LiveColumn: "email"},
			{Type: "replace_unique_constraint", Table: "app_users", LiveTable: "users", ConstraintName: "app_users_email_key", LiveConstraintName: "users_email_key"},
		},
	}

	rendered, err := adapter.RenderSchemaPlan(live, draft, plan)
	require.NoError(t, err)
	require.Len(t, rendered.ForwardSQL, 5)

	assert.Equal(t, `ALTER TABLE "users" RENAME TO "app_users"`, rendered.ForwardSQL[0])
	assert.Equal(t, `ALTER TABLE "app_users" RENAME COLUMN "id" TO "user_id"`, rendered.ForwardSQL[1])
	assert.Equal(t, `ALTER TABLE "app_users" DROP CONSTRAINT "users_email_key"`, rendered.ForwardSQL[3])
	assert.Equal(t, `ALTER TABLE "app_users" ADD CONSTRAINT "app_users_email_key" UNIQUE ("email_address")`, rendered.ForwardSQL[4])

	require.NotEmpty(t, rendered.RollbackSQL)
	assert.Equal(t, `ALTER TABLE "app_users" DROP CONSTRAINT "app_users_email_key"`, rendered.RollbackSQL[0])
	assert.Contains(t, rendered.RollbackSQL[len(rendered.RollbackSQL)-1], `ADD CONSTRAINT "users_email_key" UNIQUE ("email")`)
}

func TestMySQLRenderSchemaPlanCreatesTableWithInlinePrimaryKeyAndUniqueOnly(t *testing.T) {
	adapter := &MySQLAdapter{}
	draft := entity.TargetSchemaDraft{
		Tables: []entity.TargetTableDraft{{
			Name:           "orders_copy",
			PrimaryKeyName: "PRIMARY",
			PrimaryKey:     []string{"id"},
			Columns: []entity.TargetColumnDraft{
				{Name: "id", DataType: "int", IsNullable: false, IsPrimaryKey: true, AutoIncrement: true},
				{Name: "user_id", DataType: "int", IsNullable: false},
			},
			UniqueConstraints: []entity.TargetUniqueConstraintDraft{
				{Name: "orders_copy_user_id_key", Columns: []string{"user_id"}},
			},
			ForeignKeys: []entity.TargetFKDraft{
				{Name: "orders_copy_user_id_users_fkey", ColumnName: "user_id", ReferencedTable: "users", ReferencedColumn: "id"},
			},
		}},
	}
	plan := entity.SchemaChangePlan{
		Operations: []entity.SchemaOperation{
			{Type: "create_table", Table: "orders_copy"},
			{Type: "add_foreign_key", Table: "orders_copy", ConstraintName: "orders_copy_user_id_users_fkey"},
		},
	}

	rendered, err := adapter.RenderSchemaPlan(&entity.SchemaInfo{}, draft, plan)
	require.NoError(t, err)
	require.Len(t, rendered.ForwardSQL, 2)

	assert.Contains(t, rendered.ForwardSQL[0], "CREATE TABLE `orders_copy`")
	assert.Contains(t, rendered.ForwardSQL[0], "`id` int NOT NULL AUTO_INCREMENT")
	assert.Contains(t, rendered.ForwardSQL[0], "PRIMARY KEY (`id`)")
	assert.Contains(t, rendered.ForwardSQL[0], "CONSTRAINT `orders_copy_user_id_key` UNIQUE (`user_id`)")
	assert.NotContains(t, rendered.ForwardSQL[0], "FOREIGN KEY (`user_id`)")
	assert.Equal(t, "ALTER TABLE `orders_copy` ADD CONSTRAINT `orders_copy_user_id_users_fkey` FOREIGN KEY (`user_id`) REFERENCES `users` (`id`)", rendered.ForwardSQL[1])
	assert.Equal(t, "ALTER TABLE `orders_copy` DROP FOREIGN KEY `orders_copy_user_id_users_fkey`", rendered.RollbackSQL[0])
	assert.Equal(t, "DROP TABLE `orders_copy`", rendered.RollbackSQL[1])
}

func TestPostgresRenderSchemaPlanCreatesEnumsBeforeTablesAndDropsAfterTables(t *testing.T) {
	adapter := &PostgresAdapter{}
	draft := entity.TargetSchemaDraft{
		Enums: []entity.EnumInfo{{
			Name:   "orders_status_enum",
			Labels: []string{"draft", "paid"},
		}},
		Tables: []entity.TargetTableDraft{{
			Name: "orders",
			Columns: []entity.TargetColumnDraft{
				{Name: "id", DataType: "integer", IsNullable: false},
				{Name: "status", DataType: "enum", EnumType: "orders_status_enum", IsNullable: false},
			},
		}},
	}
	plan := entity.SchemaChangePlan{
		Operations: []entity.SchemaOperation{
			{Type: "create_enum", EnumName: "orders_status_enum"},
			{Type: "create_table", Table: "orders"},
		},
	}

	rendered, err := adapter.RenderSchemaPlan(&entity.SchemaInfo{}, draft, plan)
	require.NoError(t, err)
	require.Len(t, rendered.ForwardSQL, 2)

	assert.Equal(t, `CREATE TYPE "orders_status_enum" AS ENUM ('draft', 'paid')`, rendered.ForwardSQL[0])
	assert.Contains(t, rendered.ForwardSQL[1], `CREATE TABLE "orders"`)
	assert.Equal(t, `DROP TABLE "orders"`, rendered.RollbackSQL[0])
	assert.Equal(t, `DROP TYPE "orders_status_enum"`, rendered.RollbackSQL[1])
}

func TestPostgresRenderSchemaPlanDefersForeignKeysUntilAfterNewTablesExist(t *testing.T) {
	adapter := &PostgresAdapter{}
	draft := entity.TargetSchemaDraft{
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
	}
	plan := entity.SchemaChangePlan{
		Operations: []entity.SchemaOperation{
			{Type: "create_table", Table: "users"},
			{Type: "create_table", Table: "orders"},
			{Type: "add_foreign_key", Table: "orders", ConstraintName: "orders_user_id_fkey"},
		},
	}

	rendered, err := adapter.RenderSchemaPlan(&entity.SchemaInfo{}, draft, plan)
	require.NoError(t, err)
	require.Len(t, rendered.ForwardSQL, 3)

	assert.Contains(t, rendered.ForwardSQL[0], `CREATE TABLE "users"`)
	assert.Contains(t, rendered.ForwardSQL[1], `CREATE TABLE "orders"`)
	assert.Equal(t, `ALTER TABLE "orders" ADD CONSTRAINT "orders_user_id_fkey" FOREIGN KEY ("user_id") REFERENCES "users" ("id")`, rendered.ForwardSQL[2])
}

func TestPostgresRenderSchemaPlanNormalizesBooleanNumericDefaults(t *testing.T) {
	adapter := &PostgresAdapter{}
	zero := "0"
	draft := entity.TargetSchemaDraft{
		Tables: []entity.TargetTableDraft{{
			Name: "feature_flags",
			Columns: []entity.TargetColumnDraft{
				{Name: "enabled", DataType: "boolean", IsNullable: false, DefaultValue: &zero},
			},
		}},
	}
	plan := entity.SchemaChangePlan{
		Operations: []entity.SchemaOperation{
			{Type: "create_table", Table: "feature_flags"},
		},
	}

	rendered, err := adapter.RenderSchemaPlan(&entity.SchemaInfo{}, draft, plan)
	require.NoError(t, err)
	require.Len(t, rendered.ForwardSQL, 1)
	assert.Equal(t, `CREATE TABLE "feature_flags" ("enabled" boolean DEFAULT false NOT NULL)`, rendered.ForwardSQL[0])
}

func TestPostgresRenderSchemaPlanRendersCompositeForeignKeys(t *testing.T) {
	adapter := &PostgresAdapter{}
	draft := entity.TargetSchemaDraft{
		Tables: []entity.TargetTableDraft{
			{
				Name: "aplicativo_empresa_assinatura",
				Columns: []entity.TargetColumnDraft{
					{Name: "aplicativo_id_aplicativo", DataType: "integer", IsNullable: false},
					{Name: "empresa_assinatura_id_empresa_assinatura", DataType: "integer", IsNullable: false},
				},
				PrimaryKey: []string{"aplicativo_id_aplicativo", "empresa_assinatura_id_empresa_assinatura"},
			},
			{
				Name: "usuario_aplicativo_assinatura",
				Columns: []entity.TargetColumnDraft{
					{Name: "aplicativo_id_aplicativo", DataType: "integer", IsNullable: false},
					{Name: "empresa_assinatura_id_empresa_assinatura", DataType: "integer", IsNullable: false},
				},
				ForeignKeys: []entity.TargetFKDraft{{
					Name:              "usuario_aplicativo_assinatura_aplicativo_empresa_fkey",
					Columns:           []string{"aplicativo_id_aplicativo", "empresa_assinatura_id_empresa_assinatura"},
					ColumnName:        "aplicativo_id_aplicativo",
					ReferencedTable:   "aplicativo_empresa_assinatura",
					ReferencedColumns: []string{"aplicativo_id_aplicativo", "empresa_assinatura_id_empresa_assinatura"},
					ReferencedColumn:  "aplicativo_id_aplicativo",
				}},
			},
		},
	}
	plan := entity.SchemaChangePlan{
		Operations: []entity.SchemaOperation{
			{Type: "create_table", Table: "aplicativo_empresa_assinatura"},
			{Type: "create_table", Table: "usuario_aplicativo_assinatura"},
			{Type: "add_foreign_key", Table: "usuario_aplicativo_assinatura", ConstraintName: "usuario_aplicativo_assinatura_aplicativo_empresa_fkey"},
		},
	}

	rendered, err := adapter.RenderSchemaPlan(&entity.SchemaInfo{}, draft, plan)
	require.NoError(t, err)
	require.Len(t, rendered.ForwardSQL, 3)
	assert.Equal(
		t,
		`ALTER TABLE "usuario_aplicativo_assinatura" ADD CONSTRAINT "usuario_aplicativo_assinatura_aplicativo_empresa_fkey" FOREIGN KEY ("aplicativo_id_aplicativo", "empresa_assinatura_id_empresa_assinatura") REFERENCES "aplicativo_empresa_assinatura" ("aplicativo_id_aplicativo", "empresa_assinatura_id_empresa_assinatura")`,
		rendered.ForwardSQL[2],
	)
}

func TestPostgresRenderSchemaPlanSynthesizesPseudoForeignKeyConstraint(t *testing.T) {
	adapter := &PostgresAdapter{}
	draft := entity.TargetSchemaDraft{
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
	}
	plan := entity.SchemaChangePlan{
		Operations: []entity.SchemaOperation{
			{Type: "create_table", Table: "customers"},
			{Type: "create_table", Table: "orders"},
			{Type: "add_foreign_key", Table: "orders", ConstraintName: "orders_customer_pseudo_fk"},
		},
	}

	rendered, err := adapter.RenderSchemaPlan(&entity.SchemaInfo{}, draft, plan)
	require.NoError(t, err)
	require.Len(t, rendered.ForwardSQL, 3)
	assert.Equal(
		t,
		`ALTER TABLE "orders" ADD CONSTRAINT "orders_customer_pseudo_fk" FOREIGN KEY ("customer_id") REFERENCES "customers" ("id")`,
		rendered.ForwardSQL[2],
	)
}
