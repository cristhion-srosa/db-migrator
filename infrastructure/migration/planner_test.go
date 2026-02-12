package migration

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"go-db-migrator/domain/entity"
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

	plan := BuildPlan(mappings, schema)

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

	plan := BuildPlan(mappings, schema)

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

	plan := BuildPlan(mappings, schema)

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

	plan := BuildPlan(mappings, schema)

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

	plan := BuildPlan(mappings, schema)

	require.Len(t, plan.Steps, 2)
	assert.Equal(t, "empresa_local", plan.Steps[0].TableMapping.OriginTable)
	assert.Equal(t, "empresa_user", plan.Steps[1].TableMapping.OriginTable)
}

func TestBuildPlan_EmptyMappings(t *testing.T) {
	plan := BuildPlan(nil, &entity.SchemaInfo{})
	assert.Empty(t, plan.Steps)
}
