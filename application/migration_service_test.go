package application

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"db-migrator/domain/entity"
	"db-migrator/infrastructure/event"
)

// Reuses mock from engine tests via interface
type mockDB struct {
	rows      []map[string]interface{}
	insertPK  int64
	insertErr error
	inserts   []map[string]interface{}
}

func (m *mockDB) Connect(ctx context.Context, cfg entity.ConnectionConfig) error { return nil }
func (m *mockDB) Close() error                                                   { return nil }
func (m *mockDB) IntrospectSchema(ctx context.Context) (*entity.SchemaInfo, error) {
	return nil, nil
}
func (m *mockDB) FetchRows(ctx context.Context, table string, columns []string, orderByPK []string, offset, limit int) ([]map[string]interface{}, error) {
	if offset >= len(m.rows) {
		return nil, nil
	}
	end := offset + limit
	if end > len(m.rows) {
		end = len(m.rows)
	}
	return m.rows[offset:end], nil
}
func (m *mockDB) InsertRow(ctx context.Context, table string, values map[string]interface{}, pkColumn string) (int64, error) {
	if m.insertErr != nil {
		return 0, m.insertErr
	}
	m.inserts = append(m.inserts, values)
	m.insertPK++
	return m.insertPK, nil
}
func (m *mockDB) InsertBatch(ctx context.Context, table string, columns []string, rows [][]interface{}, pkColumn string, skipDuplicates bool) ([]int64, error) {
	if m.insertErr != nil {
		return nil, m.insertErr
	}
	for _, row := range rows {
		rowMap := make(map[string]interface{}, len(columns))
		for i, col := range columns {
			rowMap[col] = row[i]
		}
		m.inserts = append(m.inserts, rowMap)
	}
	var pks []int64
	if pkColumn != "" && !skipDuplicates {
		pks = make([]int64, len(rows))
		for i := range rows {
			m.insertPK++
			pks[i] = m.insertPK
		}
	}
	return pks, nil
}
func (m *mockDB) GetRowCount(ctx context.Context, table string) (int64, error) {
	return int64(len(m.rows)), nil
}
func (m *mockDB) CountWhere(ctx context.Context, table, condition string) (int64, error) {
	return 0, nil
}
func (m *mockDB) CountDuplicatesAcrossTables(ctx context.Context, table1 string, cols1 []string, table2 string, cols2 []string) (int64, error) {
	return 0, nil
}
func (m *mockDB) DisableFKChecks(ctx context.Context) error  { return nil }
func (m *mockDB) EnableFKChecks(ctx context.Context) error   { return nil }
func (m *mockDB) BeginTx(ctx context.Context) error          { return nil }
func (m *mockDB) CommitTx(ctx context.Context) error         { return nil }
func (m *mockDB) RollbackTx(ctx context.Context) error       { return nil }

func TestMigrationService_BuildPlan(t *testing.T) {
	emitter := event.NewMockEmitter()
	svc := NewMigrationService(&mockDB{}, &mockDB{}, emitter)

	schema := &entity.SchemaInfo{
		Tables: []entity.TableInfo{
			{Name: "users", RowCount: 100},
			{Name: "orders", RowCount: 500, ForeignKeys: []entity.FKInfo{
				{ColumnName: "user_id", ReferencedTable: "users"},
			}},
		},
	}

	mappings := []entity.TableMapping{
		{ID: "1", OriginTable: "users", TargetTable: "t_users"},
		{ID: "2", OriginTable: "orders", TargetTable: "t_orders"},
	}

	plan := svc.BuildPlan(mappings, schema)

	require.Len(t, plan.Steps, 2)
	// Users should come before orders (FK dependency)
	assert.Equal(t, "users", plan.Steps[0].TableMapping.OriginTable)
	assert.Equal(t, "orders", plan.Steps[1].TableMapping.OriginTable)
}

func TestMigrationService_Execute(t *testing.T) {
	origin := &mockDB{
		rows: []map[string]interface{}{
			{"id": int64(1), "name": "Alice"},
		},
	}
	target := &mockDB{}
	emitter := event.NewMockEmitter()

	svc := NewMigrationService(origin, target, emitter)

	schema := &entity.SchemaInfo{
		Tables: []entity.TableInfo{{Name: "users", RowCount: 1}},
	}

	plan := entity.MigrationPlan{
		Steps: []entity.MigrationStep{
			{
				Order: 1,
				TableMapping: entity.TableMapping{
					ID:          "1",
					OriginTable: "users",
					TargetTable: "t_users",
					ColumnMappings: []entity.ColumnMapping{
						{OriginColumn: "id", TargetColumn: "id"},
						{OriginColumn: "name", TargetColumn: "name"},
					},
				},
				OriginRowCount: 1,
			},
		},
	}

	err := svc.Execute(context.Background(), plan, schema, &entity.SchemaInfo{}, entity.MigrationConfig{})
	require.NoError(t, err)

	assert.Len(t, target.inserts, 1)
	assert.Equal(t, "Alice", target.inserts[0]["name"])
}
