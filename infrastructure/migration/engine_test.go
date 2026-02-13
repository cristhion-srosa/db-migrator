package migration

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"go-db-migrator/domain/entity"
)

// Mock implementations for testing

type mockDatabasePort struct {
	rows       []map[string]interface{}
	insertedPK int64
	insertErr  error
	insertCalls []map[string]interface{}
}

func (m *mockDatabasePort) Connect(ctx context.Context, cfg entity.ConnectionConfig) error { return nil }
func (m *mockDatabasePort) Close() error                                                   { return nil }
func (m *mockDatabasePort) IntrospectSchema(ctx context.Context) (*entity.SchemaInfo, error) {
	return nil, nil
}
func (m *mockDatabasePort) FetchRows(ctx context.Context, table string, columns []string, orderByPK []string, offset, limit int) ([]map[string]interface{}, error) {
	if offset >= len(m.rows) {
		return nil, nil
	}
	end := offset + limit
	if end > len(m.rows) {
		end = len(m.rows)
	}
	return m.rows[offset:end], nil
}
func (m *mockDatabasePort) InsertRow(ctx context.Context, table string, values map[string]interface{}, pkColumn string) (int64, error) {
	if m.insertErr != nil {
		return 0, m.insertErr
	}
	m.insertCalls = append(m.insertCalls, values)
	m.insertedPK++
	return m.insertedPK, nil
}
func (m *mockDatabasePort) GetRowCount(ctx context.Context, table string) (int64, error) {
	return int64(len(m.rows)), nil
}
func (m *mockDatabasePort) CountWhere(ctx context.Context, table, condition string) (int64, error) {
	return 0, nil
}
func (m *mockDatabasePort) CountDuplicatesAcrossTables(ctx context.Context, table1 string, cols1 []string, table2 string, cols2 []string) (int64, error) {
	return 0, nil
}
func (m *mockDatabasePort) DisableFKChecks(ctx context.Context) error { return nil }
func (m *mockDatabasePort) EnableFKChecks(ctx context.Context) error  { return nil }

type mockEmitter struct {
	events []struct {
		name string
		data interface{}
	}
}

func (m *mockEmitter) Emit(eventName string, data interface{}) {
	m.events = append(m.events, struct {
		name string
		data interface{}
	}{eventName, data})
}

func TestEngine_ExecuteSimple(t *testing.T) {
	origin := &mockDatabasePort{
		rows: []map[string]interface{}{
			{"id": int64(1), "name": "Alice"},
			{"id": int64(2), "name": "Bob"},
		},
	}
	target := &mockDatabasePort{}
	tracker := NewIDTracker()
	emitter := &mockEmitter{}

	engine := NewEngine(origin, target, tracker, emitter)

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
						{OriginColumn: "name", TargetColumn: "full_name"},
					},
				},
				OriginRowCount: 2,
				IsLargest:      false,
			},
		},
	}

	err := engine.Execute(context.Background(), plan)
	require.NoError(t, err)

	assert.Len(t, target.insertCalls, 2)
	assert.Equal(t, "Alice", target.insertCalls[0]["full_name"])
	assert.Equal(t, "Bob", target.insertCalls[1]["full_name"])
}

func TestEngine_ExecuteWithTransformRules(t *testing.T) {
	origin := &mockDatabasePort{
		rows: []map[string]interface{}{
			{"status": "active"},
			{"status": "inactive"},
		},
	}
	target := &mockDatabasePort{}
	tracker := NewIDTracker()
	emitter := &mockEmitter{}

	engine := NewEngine(origin, target, tracker, emitter)

	plan := entity.MigrationPlan{
		Steps: []entity.MigrationStep{
			{
				Order: 1,
				TableMapping: entity.TableMapping{
					ID:          "1",
					OriginTable: "users",
					TargetTable: "t_users",
					ColumnMappings: []entity.ColumnMapping{
						{
							OriginColumn: "status",
							TargetColumn: "is_active",
							HasMismatch:  true,
							TransformRules: []entity.TransformRule{
								{MatchType: "exact", OriginValue: "active", TargetValue: "true"},
								{MatchType: "exact", OriginValue: "inactive", TargetValue: "false"},
							},
						},
					},
				},
				OriginRowCount: 2,
			},
		},
	}

	err := engine.Execute(context.Background(), plan)
	require.NoError(t, err)

	assert.Equal(t, "true", target.insertCalls[0]["is_active"])
	assert.Equal(t, "false", target.insertCalls[1]["is_active"])
}

func TestEngine_HaltsOnInsertError(t *testing.T) {
	origin := &mockDatabasePort{
		rows: []map[string]interface{}{
			{"id": int64(1)},
			{"id": int64(2)},
		},
	}
	target := &mockDatabasePort{
		insertErr: fmt.Errorf("duplicate key violation"),
	}
	tracker := NewIDTracker()
	emitter := &mockEmitter{}

	engine := NewEngine(origin, target, tracker, emitter)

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
					},
				},
				OriginRowCount: 2,
			},
		},
	}

	err := engine.Execute(context.Background(), plan)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "duplicate key violation")

	// Only one insert attempted (halted on first error)
	assert.Empty(t, target.insertCalls)

	// Verify error was logged
	hasError := false
	for _, evt := range emitter.events {
		if evt.name == "migration:log" {
			if entry, ok := evt.data.(entity.LogEntry); ok && entry.Level == "error" {
				hasError = true
			}
		}
	}
	assert.True(t, hasError)
}

func TestEngine_Cancel(t *testing.T) {
	origin := &mockDatabasePort{
		rows: make([]map[string]interface{}, 5000),
	}
	for i := range origin.rows {
		origin.rows[i] = map[string]interface{}{"id": int64(i)}
	}

	target := &mockDatabasePort{}
	tracker := NewIDTracker()
	emitter := &mockEmitter{}

	engine := NewEngine(origin, target, tracker, emitter)

	plan := entity.MigrationPlan{
		Steps: []entity.MigrationStep{
			{
				Order: 1,
				TableMapping: entity.TableMapping{
					ID:          "1",
					OriginTable: "big_table",
					TargetTable: "t_big_table",
					ColumnMappings: []entity.ColumnMapping{
						{OriginColumn: "id", TargetColumn: "id"},
					},
				},
				OriginRowCount: 5000,
			},
		},
	}

	// Cancel immediately
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err := engine.Execute(ctx, plan)
	require.Error(t, err)
}
