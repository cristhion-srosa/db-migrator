package migration

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"db-migrator/domain/entity"
)

func TestBuildPlan_SingleTableMapping(t *testing.T) {
	mappings := []entity.TableMapping{
		{ID: "1", OriginTable: "users", TargetTable: "t_users"},
	}
	schema := &entity.SchemaInfo{
		Tables: []entity.TableInfo{
			{Name: "users", RowCount: 100},
		},
	}

	plan, err := BuildPlan(mappings, schema, entity.TargetSchemaDraft{})
	require.NoError(t, err)

	require.Len(t, plan.Steps, 1)
	assert.Equal(t, "users", plan.Steps[0].TableMapping.OriginTable)
	assert.Equal(t, int64(100), plan.Steps[0].OriginRowCount)
	assert.False(t, plan.Steps[0].IsLargest)
}

func TestBuildPlan_MultiOriginToSameTarget(t *testing.T) {
	mappings := []entity.TableMapping{
		{ID: "1", OriginTable: "admins", TargetTable: "t_users"},
		{ID: "2", OriginTable: "clients", TargetTable: "t_users"},
		{ID: "3", OriginTable: "staff", TargetTable: "t_users"},
	}
	schema := &entity.SchemaInfo{
		Tables: []entity.TableInfo{
			{Name: "admins", RowCount: 50},
			{Name: "clients", RowCount: 500},
			{Name: "staff", RowCount: 200},
		},
	}

	plan, err := BuildPlan(mappings, schema, entity.TargetSchemaDraft{})
	require.NoError(t, err)

	require.Len(t, plan.Steps, 3)

	// Largest table (clients, 500 rows) should be first and marked as IsLargest
	assert.Equal(t, "clients", plan.Steps[0].TableMapping.OriginTable)
	assert.True(t, plan.Steps[0].IsLargest)

	// Rest should not be marked as IsLargest
	assert.False(t, plan.Steps[1].IsLargest)
	assert.False(t, plan.Steps[2].IsLargest)
}

func TestBuildPlan_FKDependencyOrdering(t *testing.T) {
	mappings := []entity.TableMapping{
		{ID: "1", OriginTable: "orders", TargetTable: "t_orders"},
		{ID: "2", OriginTable: "users", TargetTable: "t_users"},
	}
	schema := &entity.SchemaInfo{
		Tables: []entity.TableInfo{
			{Name: "orders", RowCount: 1000, ForeignKeys: []entity.FKInfo{
				{ColumnName: "user_id", ReferencedTable: "users", ReferencedColumn: "id"},
			}},
			{Name: "users", RowCount: 100},
		},
	}

	plan, err := BuildPlan(mappings, schema, entity.TargetSchemaDraft{})
	require.NoError(t, err)

	require.Len(t, plan.Steps, 2)

	// users should come before orders because orders has FK to users
	assert.Equal(t, "users", plan.Steps[0].TableMapping.OriginTable)
	assert.Equal(t, "orders", plan.Steps[1].TableMapping.OriginTable)
}

func TestBuildPlan_OrderNumbersSequential(t *testing.T) {
	mappings := []entity.TableMapping{
		{ID: "1", OriginTable: "a", TargetTable: "t_a"},
		{ID: "2", OriginTable: "b", TargetTable: "t_b"},
		{ID: "3", OriginTable: "c", TargetTable: "t_c"},
	}
	schema := &entity.SchemaInfo{
		Tables: []entity.TableInfo{
			{Name: "a", RowCount: 10},
			{Name: "b", RowCount: 20},
			{Name: "c", RowCount: 30},
		},
	}

	plan, err := BuildPlan(mappings, schema, entity.TargetSchemaDraft{})
	require.NoError(t, err)

	for i, step := range plan.Steps {
		assert.Equal(t, i+1, step.Order)
	}
}

// Verifies that FK ordering works when tables are renamed (empresa_user → user).
// The planner uses origin table names for FK resolution, so empresa_local
// (referenced by empresa_user) must be ordered before empresa_user.
func TestBuildPlan_FKOrderingWithRenamedTables(t *testing.T) {
	mappings := []entity.TableMapping{
		{ID: "1", OriginTable: "empresa_user", TargetTable: "user"},
		{ID: "2", OriginTable: "empresa_local", TargetTable: "local"},
	}
	schema := &entity.SchemaInfo{
		Tables: []entity.TableInfo{
			{Name: "empresa_user", RowCount: 500, ForeignKeys: []entity.FKInfo{
				{ColumnName: "local_id", ReferencedTable: "empresa_local", ReferencedColumn: "id"},
			}},
			{Name: "empresa_local", RowCount: 50},
		},
	}

	plan, err := BuildPlan(mappings, schema, entity.TargetSchemaDraft{})
	require.NoError(t, err)

	require.Len(t, plan.Steps, 2)
	assert.Equal(t, "empresa_local", plan.Steps[0].TableMapping.OriginTable)
	assert.Equal(t, "empresa_user", plan.Steps[1].TableMapping.OriginTable)
}

func TestBuildPlan_PseudoFKDependencyOrdering(t *testing.T) {
	mappings := []entity.TableMapping{
		{
			ID:          "orders",
			OriginTable: "orders",
			TargetTable: "t_orders",
			ColumnMappings: []entity.ColumnMapping{
				{OriginColumn: "customer_id", TargetColumn: "customer_id"},
			},
		},
		{
			ID:          "customers",
			OriginTable: "customers",
			TargetTable: "t_customers",
			ColumnMappings: []entity.ColumnMapping{
				{OriginColumn: "id", TargetColumn: "id"},
			},
		},
	}
	schema := &entity.SchemaInfo{
		Tables: []entity.TableInfo{
			{Name: "orders", RowCount: 100, PrimaryKey: []string{"id"}},
			{Name: "customers", RowCount: 10, PrimaryKey: []string{"id"}},
		},
	}
	draft := entity.TargetSchemaDraft{
		Tables: []entity.TargetTableDraft{
			{
				Name:       "t_customers",
				PrimaryKey: []string{"id"},
				Columns: []entity.TargetColumnDraft{
					{Name: "id", DataType: "uuid", IsPrimaryKey: true, IsNullable: false},
				},
			},
			{
				Name: "t_orders",
				Columns: []entity.TargetColumnDraft{
					{Name: "customer_id", DataType: "uuid", IsNullable: true},
				},
				PseudoForeignKeys: []entity.TargetPseudoFKDraft{{
					Name:            "orders_customer_pseudo_fk",
					Columns:         []string{"customer_id"},
					ReferencedTable: "t_customers",
					OnMissingAction: entity.PseudoFKOnMissingKeepOld,
				}},
			},
		},
	}

	plan, err := BuildPlan(mappings, schema, draft)
	require.NoError(t, err)
	require.Len(t, plan.Steps, 2)
	assert.Equal(t, "customers", plan.Steps[0].TableMapping.OriginTable)
	assert.Equal(t, "orders", plan.Steps[1].TableMapping.OriginTable)
	require.Len(t, plan.Steps[1].PseudoForeignKeys, 1)
	assert.Equal(t, []string{"customer_id"}, plan.Steps[1].PseudoForeignKeys[0].LocalTargetColumns)
	assert.Equal(t, "t_customers", plan.Steps[1].PseudoForeignKeys[0].ReferencedTargetTable)
}

func TestBuildPlan_PseudoFKCompilesReferencedOriginLookupColumnsInOriginPKOrder(t *testing.T) {
	mappings := []entity.TableMapping{
		{
			ID:          "customer_accounts",
			OriginTable: "customer_accounts",
			TargetTable: "t_accounts",
			ColumnMappings: []entity.ColumnMapping{
				{OriginColumn: "account_tenant_id", TargetColumn: "tenant_id"},
				{OriginColumn: "account_id", TargetColumn: "account_id"},
			},
		},
		{
			ID:          "orders",
			OriginTable: "orders",
			TargetTable: "t_orders",
			ColumnMappings: []entity.ColumnMapping{
				{OriginColumn: "customer_account_id", TargetColumn: "account_id"},
				{OriginColumn: "customer_tenant_id", TargetColumn: "tenant_id"},
			},
		},
	}
	schema := &entity.SchemaInfo{
		Tables: []entity.TableInfo{
			{Name: "customer_accounts", RowCount: 10, PrimaryKey: []string{"account_tenant_id", "account_id"}},
			{Name: "orders", RowCount: 100, PrimaryKey: []string{"id"}},
		},
	}
	draft := entity.TargetSchemaDraft{
		Tables: []entity.TargetTableDraft{
			{
				Name:       "t_accounts",
				PrimaryKey: []string{"account_id", "tenant_id"},
				Columns: []entity.TargetColumnDraft{
					{Name: "account_id", DataType: "text", IsPrimaryKey: true},
					{Name: "tenant_id", DataType: "text", IsPrimaryKey: true},
				},
			},
			{
				Name: "t_orders",
				Columns: []entity.TargetColumnDraft{
					{Name: "account_id", DataType: "text", IsNullable: true},
					{Name: "tenant_id", DataType: "text", IsNullable: true},
				},
				PseudoForeignKeys: []entity.TargetPseudoFKDraft{{
					Name:            "orders_account_pseudo_fk",
					Columns:         []string{"account_id", "tenant_id"},
					ReferencedTable: "t_accounts",
					OnMissingAction: entity.PseudoFKOnMissingKeepOld,
				}},
			},
		},
	}

	plan, err := BuildPlan(mappings, schema, draft)
	require.NoError(t, err)
	require.Len(t, plan.Steps, 2)
	require.Len(t, plan.Steps[1].PseudoForeignKeys, 1)

	pseudo := plan.Steps[1].PseudoForeignKeys[0]
	assert.Equal(t, []string{"customer_account_id", "customer_tenant_id"}, pseudo.LocalOriginColumns)
	assert.Equal(t, []string{"customer_accounts"}, pseudo.ReferencedOriginTables)
	assert.Equal(t, []entity.PseudoFKOriginLookup{{
		OriginTable:        "customer_accounts",
		LocalOriginColumns: []string{"customer_tenant_id", "customer_account_id"},
	}}, pseudo.ReferencedOriginLookups)
}

func TestBuildPlan_PseudoFKCycleFails(t *testing.T) {
	mappings := []entity.TableMapping{
		{
			ID:          "a",
			OriginTable: "a",
			TargetTable: "t_a",
			ColumnMappings: []entity.ColumnMapping{
				{OriginColumn: "b_id", TargetColumn: "b_id"},
			},
		},
		{
			ID:          "b",
			OriginTable: "b",
			TargetTable: "t_b",
			ColumnMappings: []entity.ColumnMapping{
				{OriginColumn: "a_id", TargetColumn: "a_id"},
			},
		},
	}
	schema := &entity.SchemaInfo{
		Tables: []entity.TableInfo{
			{Name: "a", PrimaryKey: []string{"id"}},
			{Name: "b", PrimaryKey: []string{"id"}},
		},
	}
	draft := entity.TargetSchemaDraft{
		Tables: []entity.TargetTableDraft{
			{
				Name:       "t_a",
				PrimaryKey: []string{"id"},
				Columns: []entity.TargetColumnDraft{
					{Name: "id", DataType: "uuid", IsPrimaryKey: true, IsNullable: false},
					{Name: "b_id", DataType: "uuid", IsNullable: true},
				},
				PseudoForeignKeys: []entity.TargetPseudoFKDraft{{
					Name:            "t_a_b_pseudo_fk",
					Columns:         []string{"b_id"},
					ReferencedTable: "t_b",
					OnMissingAction: entity.PseudoFKOnMissingKeepOld,
				}},
			},
			{
				Name:       "t_b",
				PrimaryKey: []string{"id"},
				Columns: []entity.TargetColumnDraft{
					{Name: "id", DataType: "uuid", IsPrimaryKey: true, IsNullable: false},
					{Name: "a_id", DataType: "uuid", IsNullable: true},
				},
				PseudoForeignKeys: []entity.TargetPseudoFKDraft{{
					Name:            "t_b_a_pseudo_fk",
					Columns:         []string{"a_id"},
					ReferencedTable: "t_a",
					OnMissingAction: entity.PseudoFKOnMissingKeepOld,
				}},
			},
		},
	}

	_, err := BuildPlan(mappings, schema, draft)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "dependency cycle")
}

func TestBuildPlan_PseudoFKRejectsSetNullOnNotNullableColumn(t *testing.T) {
	mappings := []entity.TableMapping{{
		ID:          "orders",
		OriginTable: "orders",
		TargetTable: "t_orders",
		ColumnMappings: []entity.ColumnMapping{
			{OriginColumn: "customer_id", TargetColumn: "customer_id"},
		},
	}}
	schema := &entity.SchemaInfo{
		Tables: []entity.TableInfo{
			{Name: "orders", PrimaryKey: []string{"id"}},
			{Name: "customers", PrimaryKey: []string{"id"}},
		},
	}
	draft := entity.TargetSchemaDraft{
		Tables: []entity.TargetTableDraft{
			{
				Name:       "t_customers",
				PrimaryKey: []string{"id"},
				Columns: []entity.TargetColumnDraft{
					{Name: "id", DataType: "uuid", IsPrimaryKey: true, IsNullable: false},
				},
			},
			{
				Name: "t_orders",
				Columns: []entity.TargetColumnDraft{
					{Name: "customer_id", DataType: "uuid", IsNullable: false},
				},
				PseudoForeignKeys: []entity.TargetPseudoFKDraft{{
					Name:            "orders_customer_pseudo_fk",
					Columns:         []string{"customer_id"},
					ReferencedTable: "t_customers",
					OnMissingAction: entity.PseudoFKOnMissingSetNull,
				}},
			},
		},
	}

	_, err := BuildPlan(mappings, schema, draft)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "cannot set NULL")
}

func TestBuildPlan_EmptyMappings(t *testing.T) {
	plan, err := BuildPlan(nil, &entity.SchemaInfo{}, entity.TargetSchemaDraft{})
	require.NoError(t, err)
	assert.Empty(t, plan.Steps)
}
