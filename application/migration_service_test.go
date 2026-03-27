package application

import (
	"context"
	"fmt"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"db-migrator/domain/entity"
	"db-migrator/domain/port"
	"db-migrator/infrastructure/event"
)

// Reuses mock from engine tests via interface
type mockDB struct {
	rows           []map[string]interface{}
	rowsByTable    map[string][]map[string]interface{}
	insertPK       int64
	insertErr      error
	inserts        []map[string]interface{}
	insertsByTable map[string][]map[string]interface{}
	fetchCalls     []port.FetchRowsRequest
}

func (m *mockDB) Driver() string                                                 { return "postgres" }
func (m *mockDB) Connect(ctx context.Context, cfg entity.ConnectionConfig) error { return nil }
func (m *mockDB) Close() error                                                   { return nil }
func (m *mockDB) IntrospectSchema(ctx context.Context) (*entity.SchemaInfo, error) {
	return nil, nil
}
func (m *mockDB) BeginBulkLoad(ctx context.Context, spec entity.BulkLoadSpec) (port.BulkLoadSession, error) {
	return &mockDBBulkSession{db: m, spec: spec}, nil
}
func (m *mockDB) FetchRows(ctx context.Context, table string, req port.FetchRowsRequest) ([]map[string]interface{}, error) {
	m.fetchCalls = append(m.fetchCalls, req)

	rows := m.rows
	if m.rowsByTable != nil {
		rows = m.rowsByTable[table]
	}

	if len(req.OrderBy) == 0 {
		if req.Offset >= len(rows) {
			return nil, nil
		}
		end := req.Offset + req.Limit
		if end > len(rows) {
			end = len(rows)
		}
		return rows[req.Offset:end], nil
	}

	start := 0
	if len(req.After) > 0 {
		start = len(rows)
		for i, row := range rows {
			if compareMockDBRowToCursor(row, req.OrderBy, req.After) > 0 {
				start = i
				break
			}
		}
	}
	if start >= len(rows) {
		return nil, nil
	}

	end := start + req.Limit
	if end > len(rows) {
		end = len(rows)
	}
	return rows[start:end], nil
}
func (m *mockDB) InsertRow(ctx context.Context, table string, values map[string]interface{}, pkColumn string) (interface{}, error) {
	if m.insertErr != nil {
		return nil, m.insertErr
	}
	m.inserts = append(m.inserts, values)
	if m.insertsByTable == nil {
		m.insertsByTable = make(map[string][]map[string]interface{})
	}
	m.insertsByTable[table] = append(m.insertsByTable[table], values)
	m.insertPK++
	return m.insertPK, nil
}
func (m *mockDB) InsertBatch(ctx context.Context, table string, columns []string, rows [][]interface{}, pkColumn string, skipDuplicates bool) ([]interface{}, error) {
	if m.insertErr != nil {
		return nil, m.insertErr
	}
	for _, row := range rows {
		rowMap := make(map[string]interface{}, len(columns))
		for i, col := range columns {
			rowMap[col] = row[i]
		}
		m.inserts = append(m.inserts, rowMap)
		if m.insertsByTable == nil {
			m.insertsByTable = make(map[string][]map[string]interface{})
		}
		m.insertsByTable[table] = append(m.insertsByTable[table], rowMap)
	}
	var pks []interface{}
	if pkColumn != "" && !skipDuplicates {
		pks = make([]interface{}, len(rows))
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
func (m *mockDB) DisableFKChecks(ctx context.Context) error { return nil }
func (m *mockDB) EnableFKChecks(ctx context.Context) error  { return nil }
func (m *mockDB) BeginTx(ctx context.Context) error         { return nil }
func (m *mockDB) CommitTx(ctx context.Context) error        { return nil }
func (m *mockDB) RollbackTx(ctx context.Context) error      { return nil }
func (m *mockDB) RenderSchemaPlan(live *entity.SchemaInfo, draft entity.TargetSchemaDraft, plan entity.SchemaChangePlan) (entity.SchemaChangePlan, error) {
	return plan, nil
}
func (m *mockDB) ApplySchemaPlan(ctx context.Context, plan entity.SchemaChangePlan) error { return nil }
func (m *mockDB) RollbackSchemaPlan(ctx context.Context, plan entity.SchemaChangePlan) error {
	return nil
}

type mockDBBulkSession struct {
	db     *mockDB
	spec   entity.BulkLoadSpec
	staged []entity.StagedRow
}

func (s *mockDBBulkSession) StageRows(ctx context.Context, rows []entity.StagedRow) error {
	if s.db.insertErr != nil {
		return s.db.insertErr
	}
	s.staged = append(s.staged, rows...)
	return nil
}

func (s *mockDBBulkSession) Commit(ctx context.Context) (entity.BulkLoadResult, error) {
	if s.db.insertErr != nil {
		return entity.BulkLoadResult{}, s.db.insertErr
	}
	result := entity.BulkLoadResult{InsertedRows: int64(len(s.staged))}
	for _, row := range s.staged {
		rowMap := make(map[string]interface{}, len(s.spec.TargetColumns))
		for i, col := range s.spec.TargetColumns {
			rowMap[col] = row.Values[i]
		}
		s.db.inserts = append(s.db.inserts, rowMap)
		if s.db.insertsByTable == nil {
			s.db.insertsByTable = make(map[string][]map[string]interface{})
		}
		s.db.insertsByTable[s.spec.TargetTable] = append(s.db.insertsByTable[s.spec.TargetTable], rowMap)

		if row.OriginPKToken == "" {
			continue
		}
		if !s.spec.NeedsNewPK {
			pkColumns := s.spec.TargetTableInfo.PrimaryKey
			if len(pkColumns) == 1 {
				idx := indexOfTargetColumn(s.spec.TargetColumns, pkColumns[0])
				if idx >= 0 {
					result.IDMappings = append(result.IDMappings, entity.BulkLoadResolvedID{
						OriginPKToken: row.OriginPKToken,
						TargetPK:      row.Values[idx],
					})
				}
			}
			continue
		}

		pk := interface{}(nil)
		if idx := indexOfTargetColumn(s.spec.TargetColumns, s.spec.TargetPKColumn); idx >= 0 {
			pk = row.Values[idx]
		} else {
			s.db.insertPK++
			pk = s.db.insertPK
		}
		result.IDMappings = append(result.IDMappings, entity.BulkLoadResolvedID{
			OriginPKToken: row.OriginPKToken,
			TargetPK:      pk,
		})
	}
	return result, nil
}

func (s *mockDBBulkSession) Abort(ctx context.Context) error { return nil }

func indexOfTargetColumn(columns []string, needle string) int {
	for i, column := range columns {
		if column == needle {
			return i
		}
	}
	return -1
}

func compareMockDBRowToCursor(row map[string]interface{}, orderBy []string, after []interface{}) int {
	for i, column := range orderBy {
		switch compareMockDBValues(row[column], after[i]) {
		case 1:
			return 1
		case -1:
			return -1
		}
	}
	return 0
}

func compareMockDBValues(left interface{}, right interface{}) int {
	switch l := left.(type) {
	case int64:
		r := right.(int64)
		switch {
		case l > r:
			return 1
		case l < r:
			return -1
		default:
			return 0
		}
	case string:
		r := right.(string)
		switch {
		case l > r:
			return 1
		case l < r:
			return -1
		default:
			return 0
		}
	default:
		leftValue := fmt.Sprint(left)
		rightValue := fmt.Sprint(right)
		switch {
		case leftValue > rightValue:
			return 1
		case leftValue < rightValue:
			return -1
		default:
			return 0
		}
	}
}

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

	err := svc.Execute(context.Background(), plan, entity.SchemaChangePlan{}, schema, &entity.SchemaInfo{}, entity.MigrationConfig{})
	require.NoError(t, err)

	assert.Len(t, target.inserts, 1)
	assert.Equal(t, "Alice", target.inserts[0]["name"])
}

func TestMigrationService_ExecuteGeneratesUUIDv7PrimaryKeys(t *testing.T) {
	origin := &mockDB{
		rowsByTable: map[string][]map[string]interface{}{
			"users": {
				{"id": int64(1), "name": "Alice"},
			},
		},
	}
	target := &mockDB{}
	emitter := event.NewMockEmitter()

	svc := NewMigrationService(origin, target, emitter)

	originSchema := &entity.SchemaInfo{
		Tables: []entity.TableInfo{{
			Name:       "users",
			RowCount:   1,
			PrimaryKey: []string{"id"},
		}},
	}
	targetSchema := &entity.SchemaInfo{
		Tables: []entity.TableInfo{{
			Name:       "t_users",
			PrimaryKey: []string{"id"},
			Columns: []entity.ColumnInfo{
				{Name: "id", DataType: "uuid", IsPrimaryKey: true},
				{Name: "name", DataType: "text"},
			},
		}},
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
						{OriginColumn: "id", TargetColumn: "id", OriginType: "int", TargetType: "uuid"},
						{OriginColumn: "name", TargetColumn: "name"},
					},
				},
				OriginRowCount: 1,
			},
		},
	}

	err := svc.Execute(context.Background(), plan, entity.SchemaChangePlan{}, originSchema, targetSchema, entity.MigrationConfig{})
	require.NoError(t, err)
	require.Len(t, target.insertsByTable["t_users"], 1)

	insertedID, ok := target.insertsByTable["t_users"][0]["id"].(string)
	require.True(t, ok)
	parsed, err := uuid.Parse(insertedID)
	require.NoError(t, err)
	assert.Equal(t, uuid.Version(7), parsed.Version())
}

func TestMigrationService_ExecuteUsesSelectedUUIDv4Strategy(t *testing.T) {
	origin := &mockDB{
		rowsByTable: map[string][]map[string]interface{}{
			"users": {
				{"id": int64(1), "name": "Alice"},
			},
		},
	}
	target := &mockDB{}
	emitter := event.NewMockEmitter()

	svc := NewMigrationService(origin, target, emitter)

	originSchema := &entity.SchemaInfo{
		Tables: []entity.TableInfo{{
			Name:       "users",
			RowCount:   1,
			PrimaryKey: []string{"id"},
		}},
	}
	targetSchema := &entity.SchemaInfo{
		Tables: []entity.TableInfo{{
			Name:       "t_users",
			PrimaryKey: []string{"id"},
			Columns: []entity.ColumnInfo{
				{Name: "id", DataType: "uuid", IsPrimaryKey: true},
				{Name: "name", DataType: "text"},
			},
		}},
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
						{OriginColumn: "id", TargetColumn: "id", OriginType: "int", TargetType: "uuid"},
						{OriginColumn: "name", TargetColumn: "name"},
					},
				},
				OriginRowCount: 1,
			},
		},
	}
	schemaPlan := entity.SchemaChangePlan{
		ColumnGeneration: []entity.ColumnGenerationStrategy{
			{Table: "t_users", Column: "id", Strategy: "uuidv4"},
		},
	}

	err := svc.Execute(context.Background(), plan, schemaPlan, originSchema, targetSchema, entity.MigrationConfig{})
	require.NoError(t, err)
	require.Len(t, target.insertsByTable["t_users"], 1)

	insertedID, ok := target.insertsByTable["t_users"][0]["id"].(string)
	require.True(t, ok)
	parsed, err := uuid.Parse(insertedID)
	require.NoError(t, err)
	assert.Equal(t, uuid.Version(4), parsed.Version())
}

func TestMigrationService_ExecuteTracksUnmappedOriginPrimaryKeysForGeneratedTargets(t *testing.T) {
	origin := &mockDB{
		rowsByTable: map[string][]map[string]interface{}{
			"users": {
				{"id": int64(1), "name": "Alice"},
			},
			"orders": {
				{"id": int64(10), "user_id": int64(1)},
			},
		},
	}
	target := &mockDB{}
	emitter := event.NewMockEmitter()

	svc := NewMigrationService(origin, target, emitter)

	originSchema := &entity.SchemaInfo{
		Tables: []entity.TableInfo{
			{
				Name:       "users",
				RowCount:   1,
				PrimaryKey: []string{"id"},
			},
			{
				Name:       "orders",
				RowCount:   1,
				PrimaryKey: []string{"id"},
				ForeignKeys: []entity.FKInfo{
					{ColumnName: "user_id", ReferencedTable: "users"},
				},
			},
		},
	}
	targetSchema := &entity.SchemaInfo{
		Tables: []entity.TableInfo{
			{
				Name:       "t_users",
				PrimaryKey: []string{"id"},
				Columns: []entity.ColumnInfo{
					{Name: "id", DataType: "uuid", IsPrimaryKey: true},
					{Name: "name", DataType: "text"},
				},
			},
			{
				Name: "t_orders",
				Columns: []entity.ColumnInfo{
					{Name: "user_id", DataType: "uuid"},
				},
			},
		},
	}

	plan := entity.MigrationPlan{
		Steps: []entity.MigrationStep{
			{
				Order: 1,
				TableMapping: entity.TableMapping{
					ID:          "users",
					OriginTable: "users",
					TargetTable: "t_users",
					ColumnMappings: []entity.ColumnMapping{
						{OriginColumn: "name", TargetColumn: "name"},
					},
				},
				OriginRowCount: 1,
			},
			{
				Order: 2,
				TableMapping: entity.TableMapping{
					ID:          "orders",
					OriginTable: "orders",
					TargetTable: "t_orders",
					ColumnMappings: []entity.ColumnMapping{
						{OriginColumn: "user_id", TargetColumn: "user_id", OriginType: "int", TargetType: "uuid"},
					},
				},
				OriginRowCount: 1,
			},
		},
	}

	err := svc.Execute(context.Background(), plan, entity.SchemaChangePlan{}, originSchema, targetSchema, entity.MigrationConfig{})
	require.NoError(t, err)

	require.Len(t, origin.fetchCalls, 4)
	assert.Equal(t, []string{"name", "id"}, origin.fetchCalls[0].Columns)
	require.Len(t, target.insertsByTable["t_users"], 1)
	require.Len(t, target.insertsByTable["t_orders"], 1)

	insertedID, ok := target.insertsByTable["t_users"][0]["id"].(string)
	require.True(t, ok)
	_, err = uuid.Parse(insertedID)
	require.NoError(t, err)
	assert.Equal(t, insertedID, target.insertsByTable["t_orders"][0]["user_id"])
}
