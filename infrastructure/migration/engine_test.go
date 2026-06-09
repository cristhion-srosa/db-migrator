package migration

import (
	"context"
	"fmt"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"db-migrator/domain/entity"
	"db-migrator/domain/port"
	"db-migrator/domain/rule"
)

// Mock implementations for testing

type mockDatabasePort struct {
	rows        []map[string]interface{}
	rowsByTable map[string][]map[string]interface{}
	insertedPK  int64
	insertErr   error
	returnedPKs []interface{}
	fetchCalls  []port.FetchRowsRequest
	bulkSpecs   []entity.BulkLoadSpec
	bulkCommit  func(spec entity.BulkLoadSpec, staged []entity.StagedRow) (entity.BulkLoadResult, error)
	// Row-by-row insert tracking
	insertCalls        []map[string]interface{}
	insertCallsByTable map[string][]map[string]interface{}
	// Batch insert tracking
	batchCalls []struct {
		table   string
		columns []string
		rows    [][]interface{}
	}
}

func (m *mockDatabasePort) Driver() string { return "postgres" }
func (m *mockDatabasePort) Connect(ctx context.Context, cfg entity.ConnectionConfig) error {
	return nil
}
func (m *mockDatabasePort) Close() error { return nil }
func (m *mockDatabasePort) IntrospectSchema(ctx context.Context) (*entity.SchemaInfo, error) {
	return nil, nil
}
func (m *mockDatabasePort) BeginBulkLoad(ctx context.Context, spec entity.BulkLoadSpec) (port.BulkLoadSession, error) {
	m.bulkSpecs = append(m.bulkSpecs, spec)
	return &mockBulkLoadSession{db: m, spec: spec}, nil
}
func (m *mockDatabasePort) FetchRows(ctx context.Context, table string, req port.FetchRowsRequest) ([]map[string]interface{}, error) {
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
			if compareRowToCursor(row, req.OrderBy, req.After) > 0 {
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
func (m *mockDatabasePort) InsertRow(ctx context.Context, table string, values map[string]interface{}, pkColumn string) (interface{}, error) {
	if m.insertErr != nil {
		return nil, m.insertErr
	}
	m.insertCalls = append(m.insertCalls, values)
	if m.insertCallsByTable == nil {
		m.insertCallsByTable = make(map[string][]map[string]interface{})
	}
	m.insertCallsByTable[table] = append(m.insertCallsByTable[table], values)
	if pkColumn != "" && len(m.returnedPKs) > 0 {
		next := m.returnedPKs[0]
		m.returnedPKs = m.returnedPKs[1:]
		return next, nil
	}
	m.insertedPK++
	return m.insertedPK, nil
}
func (m *mockDatabasePort) InsertBatch(ctx context.Context, table string, columns []string, rows [][]interface{}, pkColumn string, skipDuplicates bool) ([]interface{}, error) {
	if m.insertErr != nil {
		return nil, m.insertErr
	}
	m.batchCalls = append(m.batchCalls, struct {
		table   string
		columns []string
		rows    [][]interface{}
	}{table, columns, rows})

	// Also track as insertCalls for backward-compatible assertions
	for _, row := range rows {
		rowMap := make(map[string]interface{}, len(columns))
		for i, col := range columns {
			rowMap[col] = row[i]
		}
		m.insertCalls = append(m.insertCalls, rowMap)
		if m.insertCallsByTable == nil {
			m.insertCallsByTable = make(map[string][]map[string]interface{})
		}
		m.insertCallsByTable[table] = append(m.insertCallsByTable[table], rowMap)
	}

	// Generate sequential PKs if pkColumn is requested
	var pks []interface{}
	if pkColumn != "" && !skipDuplicates {
		if len(m.returnedPKs) >= len(rows) {
			pks = append([]interface{}(nil), m.returnedPKs[:len(rows)]...)
			m.returnedPKs = m.returnedPKs[len(rows):]
			return pks, nil
		}
		pks = make([]interface{}, len(rows))
		for i := range rows {
			m.insertedPK++
			pks[i] = m.insertedPK
		}
	}
	return pks, nil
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
func (m *mockDatabasePort) BeginTx(ctx context.Context) error         { return nil }
func (m *mockDatabasePort) CommitTx(ctx context.Context) error        { return nil }
func (m *mockDatabasePort) RollbackTx(ctx context.Context) error      { return nil }
func (m *mockDatabasePort) RenderSchemaPlan(live *entity.SchemaInfo, draft entity.TargetSchemaDraft, plan entity.SchemaChangePlan) (entity.SchemaChangePlan, error) {
	return plan, nil
}
func (m *mockDatabasePort) ApplySchemaPlan(ctx context.Context, plan entity.SchemaChangePlan) error {
	return nil
}
func (m *mockDatabasePort) RollbackSchemaPlan(ctx context.Context, plan entity.SchemaChangePlan) error {
	return nil
}

type mockBulkLoadSession struct {
	db      *mockDatabasePort
	spec    entity.BulkLoadSpec
	staged  []entity.StagedRow
	batches []struct {
		table   string
		columns []string
		rows    [][]interface{}
	}
	closed bool
}

func (s *mockBulkLoadSession) StageRows(ctx context.Context, rows []entity.StagedRow) error {
	if s.db.insertErr != nil {
		return s.db.insertErr
	}
	stagedBatch := make([][]interface{}, len(rows))
	for i, row := range rows {
		s.staged = append(s.staged, row)
		stagedBatch[i] = append([]interface{}(nil), row.Values...)
	}
	s.batches = append(s.batches, struct {
		table   string
		columns []string
		rows    [][]interface{}
	}{
		table:   s.spec.TargetTable,
		columns: append([]string(nil), s.spec.TargetColumns...),
		rows:    stagedBatch,
	})
	return nil
}

func (s *mockBulkLoadSession) Commit(ctx context.Context) (entity.BulkLoadResult, error) {
	if s.closed {
		return entity.BulkLoadResult{}, fmt.Errorf("bulk session closed")
	}
	if s.db.insertErr != nil {
		return entity.BulkLoadResult{}, s.db.insertErr
	}
	s.closed = true

	for _, batch := range s.batches {
		s.db.batchCalls = append(s.db.batchCalls, batch)
		for _, row := range batch.rows {
			rowMap := make(map[string]interface{}, len(batch.columns))
			for i, col := range batch.columns {
				rowMap[col] = row[i]
			}
			s.db.insertCalls = append(s.db.insertCalls, rowMap)
			if s.db.insertCallsByTable == nil {
				s.db.insertCallsByTable = make(map[string][]map[string]interface{})
			}
			s.db.insertCallsByTable[batch.table] = append(s.db.insertCallsByTable[batch.table], rowMap)
		}
	}

	if s.db.bulkCommit != nil {
		return s.db.bulkCommit(s.spec, append([]entity.StagedRow(nil), s.staged...))
	}

	return s.defaultResult(), nil
}

func (s *mockBulkLoadSession) Abort(ctx context.Context) error {
	s.closed = true
	return nil
}

func (s *mockBulkLoadSession) defaultResult() entity.BulkLoadResult {
	result := entity.BulkLoadResult{
		InsertedRows: int64(len(s.staged)),
	}
	if !s.spec.NeedsNewPK {
		pkColumns := s.spec.TargetTableInfo.PrimaryKey
		if len(pkColumns) == 0 {
			return result
		}
		for _, row := range s.staged {
			if row.OriginPKToken == "" {
				continue
			}
			result.IDMappings = append(result.IDMappings, entity.BulkLoadResolvedID{
				OriginPKToken: row.OriginPKToken,
				TargetPK:      stagedPKValue(s.spec.TargetColumns, pkColumns, row.Values),
			})
		}
		return result
	}

	if s.spec.TargetPKColumn == "" {
		return result
	}

	targetIndex := indexOfColumn(s.spec.TargetColumns, s.spec.TargetPKColumn)
	for _, row := range s.staged {
		if row.OriginPKToken == "" {
			continue
		}
		pk := interface{}(nil)
		switch {
		case targetIndex >= 0:
			pk = row.Values[targetIndex]
		case len(s.db.returnedPKs) > 0:
			pk = s.db.returnedPKs[0]
			s.db.returnedPKs = s.db.returnedPKs[1:]
		default:
			s.db.insertedPK++
			pk = s.db.insertedPK
		}
		result.IDMappings = append(result.IDMappings, entity.BulkLoadResolvedID{
			OriginPKToken: row.OriginPKToken,
			TargetPK:      pk,
		})
	}
	return result
}

func indexOfColumn(columns []string, needle string) int {
	for i, column := range columns {
		if column == needle {
			return i
		}
	}
	return -1
}

func stagedPKValue(targetColumns []string, pkColumns []string, values []interface{}) interface{} {
	if len(pkColumns) == 1 {
		return values[indexOfColumn(targetColumns, pkColumns[0])]
	}
	composite := make([]interface{}, len(pkColumns))
	for i, column := range pkColumns {
		composite[i] = values[indexOfColumn(targetColumns, column)]
	}
	return composite
}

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

func compareRowToCursor(row map[string]interface{}, orderBy []string, after []interface{}) int {
	for i, column := range orderBy {
		switch compareTestValues(row[column], after[i]) {
		case 1:
			return 1
		case -1:
			return -1
		}
	}
	return 0
}

func compareTestValues(left interface{}, right interface{}) int {
	switch l := left.(type) {
	case int:
		r := right.(int)
		switch {
		case l > r:
			return 1
		case l < r:
			return -1
		default:
			return 0
		}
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

func TestEngine_AppliesTransformRulesWithoutTypeMismatchAndSkipsRows(t *testing.T) {
	origin := &mockDatabasePort{
		rows: []map[string]interface{}{
			{"external_id": "550e8400-e29b-41d4-a716-446655440000"},
			{"external_id": "not-a-uuid"},
		},
	}
	target := &mockDatabasePort{}
	engine := NewEngine(origin, target, NewIDTracker(), &mockEmitter{})

	plan := entity.MigrationPlan{
		Steps: []entity.MigrationStep{{
			Order: 1,
			TableMapping: entity.TableMapping{
				ID:          "1",
				OriginTable: "users",
				TargetTable: "t_users",
				ColumnMappings: []entity.ColumnMapping{
					{
						OriginColumn: "external_id",
						TargetColumn: "external_id",
						OriginType:   "varchar(36)",
						TargetType:   "uuid",
						TransformRules: []entity.TransformRule{
							{MatchType: "regex", OriginValue: `(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[1-8][0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`, TargetValue: rule.TransformTargetValueKeep},
							{MatchType: "default", OriginValue: "*", TargetValue: rule.TransformTargetValueSkipRow},
						},
					},
				},
			},
			OriginRowCount: 2,
		}},
	}

	err := engine.Execute(context.Background(), plan)
	require.NoError(t, err)
	require.Len(t, target.insertCalls, 1)
	assert.Equal(t, "550e8400-e29b-41d4-a716-446655440000", target.insertCalls[0]["external_id"])
}

func TestEngine_AppliesTransformExpressionBeforeRules(t *testing.T) {
	origin := &mockDatabasePort{
		rows: []map[string]interface{}{
			{"status": " Sim "},
		},
	}
	target := &mockDatabasePort{}
	engine := NewEngine(origin, target, NewIDTracker(), &mockEmitter{})

	plan := entity.MigrationPlan{
		Steps: []entity.MigrationStep{{
			Order: 1,
			TableMapping: entity.TableMapping{
				ID:          "1",
				OriginTable: "users",
				TargetTable: "t_users",
				ColumnMappings: []entity.ColumnMapping{
					{
						OriginColumn:        "status",
						TargetColumn:        "is_active",
						OriginType:          "varchar(20)",
						TargetType:          "boolean",
						TransformExpression: `trim | lower`,
						TransformRules: []entity.TransformRule{
							{MatchType: "exact", OriginValue: "sim", TargetValue: "true"},
							{MatchType: "default", OriginValue: "*", TargetValue: rule.TransformTargetValueNull},
						},
					},
				},
			},
			OriginRowCount: 1,
		}},
	}

	err := engine.Execute(context.Background(), plan)
	require.NoError(t, err)
	require.Len(t, target.insertCalls, 1)
	assert.Equal(t, true, target.insertCalls[0]["is_active"])
}

func TestEngine_AppliesRealForeignKeyTupleResolution(t *testing.T) {
	origin := &mockDatabasePort{
		rowsByTable: map[string][]map[string]interface{}{
			"orders": {
				{"id": int64(10), "customer_id": int64(2)},
			},
		},
	}
	target := &mockDatabasePort{}
	engine := NewEngine(origin, target, NewIDTracker(), &mockEmitter{})
	engine.SetOriginFKs(map[string][]entity.FKInfo{
		"orders": {{
			ConstraintName:   "orders_customer_id_fkey",
			ColumnName:       "customer_id",
			ReferencedTable:  "customers",
			ReferencedColumn: "id",
		}},
	})
	engine.SetOriginPKs(map[string][]string{
		"orders":    {"id"},
		"customers": {"id"},
	})

	plan := entity.MigrationPlan{
		Steps: []entity.MigrationStep{{
			Order: 1,
			TableMapping: entity.TableMapping{
				ID:          "orders",
				OriginTable: "orders",
				TargetTable: "t_orders",
				ColumnMappings: []entity.ColumnMapping{
					{OriginColumn: "id", TargetColumn: "id", OriginType: "int", TargetType: "int"},
					{OriginColumn: "customer_id", TargetColumn: "customer_id", OriginType: "int", TargetType: "int"},
				},
				TupleResolutions: []entity.TupleResolutionRule{{
					IssueID:       "fk_missing_reference:orders:t_orders:customer_id:customer_id",
					OriginColumns: []string{"customer_id"},
					TargetColumns: []string{"customer_id"},
					Resolution:    entity.ValidationResolutionNullTuple,
				}},
			},
			OriginRowCount: 1,
		}},
	}

	err := engine.Execute(context.Background(), plan)
	require.NoError(t, err)
	require.Len(t, target.insertCallsByTable["t_orders"], 1)
	assert.Nil(t, target.insertCallsByTable["t_orders"][0]["customer_id"])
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

	// No rows inserted (batch failed)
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

func TestEngine_BatchAccumulation(t *testing.T) {
	// Create enough rows to trigger multiple batch flushes
	rowCount := defaultInsertBatchSize + 50
	rows := make([]map[string]interface{}, rowCount)
	for i := range rows {
		rows[i] = map[string]interface{}{"id": int64(i), "name": fmt.Sprintf("user_%d", i)}
	}

	origin := &mockDatabasePort{rows: rows}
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
						{OriginColumn: "name", TargetColumn: "name"},
					},
				},
				OriginRowCount: int64(rowCount),
			},
		},
	}

	err := engine.Execute(context.Background(), plan)
	require.NoError(t, err)

	// Should have 2 batch calls: one full batch + one partial
	assert.Len(t, target.batchCalls, 2)
	assert.Len(t, target.batchCalls[0].rows, defaultInsertBatchSize)
	assert.Len(t, target.batchCalls[1].rows, 50)

	// Total rows inserted
	assert.Len(t, target.insertCalls, rowCount)
}

func TestEngine_GeneratesUUIDv7PrimaryKeysAndRewritesForeignKeys(t *testing.T) {
	origin := &mockDatabasePort{
		rowsByTable: map[string][]map[string]interface{}{
			"users": {
				{"id": int64(1), "name": "Alice"},
				{"id": int64(2), "name": "Bob"},
			},
			"orders": {
				{"id": int64(10), "user_id": int64(1)},
				{"id": int64(11), "user_id": int64(2)},
			},
		},
	}
	target := &mockDatabasePort{}
	tracker := NewIDTracker()
	emitter := &mockEmitter{}

	engine := NewEngine(origin, target, tracker, emitter)
	engine.SetOriginPKs(map[string][]string{
		"users":  {"id"},
		"orders": {"id"},
	})
	engine.SetOriginFKs(map[string][]entity.FKInfo{
		"orders": {
			{ColumnName: "user_id", ReferencedTable: "users"},
		},
	})
	engine.SetTargetTables(map[string]entity.TableInfo{
		"t_users": {
			Name:       "t_users",
			PrimaryKey: []string{"id"},
			Columns: []entity.ColumnInfo{
				{Name: "id", DataType: "uuid", IsPrimaryKey: true},
				{Name: "name", DataType: "text"},
			},
		},
		"t_orders": {
			Name: "t_orders",
			Columns: []entity.ColumnInfo{
				{Name: "user_id", DataType: "uuid"},
			},
		},
	})

	plan := entity.MigrationPlan{
		Steps: []entity.MigrationStep{
			{
				Order: 1,
				TableMapping: entity.TableMapping{
					ID:          "users",
					OriginTable: "users",
					TargetTable: "t_users",
					ColumnMappings: []entity.ColumnMapping{
						{OriginColumn: "id", TargetColumn: "id", OriginType: "int", TargetType: "uuid"},
						{OriginColumn: "name", TargetColumn: "name"},
					},
				},
				OriginRowCount: 2,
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
				OriginRowCount: 2,
			},
		},
	}

	err := engine.Execute(context.Background(), plan)
	require.NoError(t, err)
	require.Len(t, target.insertCallsByTable["t_users"], 2)
	require.Len(t, target.insertCallsByTable["t_orders"], 2)

	firstUserID, ok := target.insertCallsByTable["t_users"][0]["id"].(string)
	require.True(t, ok)
	secondUserID, ok := target.insertCallsByTable["t_users"][1]["id"].(string)
	require.True(t, ok)

	firstUUID, err := uuid.Parse(firstUserID)
	require.NoError(t, err)
	secondUUID, err := uuid.Parse(secondUserID)
	require.NoError(t, err)
	assert.Equal(t, uuid.Version(7), firstUUID.Version())
	assert.Equal(t, uuid.Version(7), secondUUID.Version())

	assert.Equal(t, firstUserID, target.insertCallsByTable["t_orders"][0]["user_id"])
	assert.Equal(t, secondUserID, target.insertCallsByTable["t_orders"][1]["user_id"])
}

func TestEngine_RewritesCompositeForeignKeysUsingTrackedCompositeTargetKeys(t *testing.T) {
	origin := &mockDatabasePort{
		rowsByTable: map[string][]map[string]interface{}{
			"users": {
				{"country_code": "BR", "id": int64(1), "name": "Alice"},
				{"country_code": "US", "id": int64(2), "name": "Bob"},
			},
			"orders": {
				{"id": int64(10), "user_id": int64(1), "user_country_code": "BR"},
				{"id": int64(11), "user_id": int64(2), "user_country_code": "US"},
			},
		},
	}
	target := &mockDatabasePort{}
	tracker := NewIDTracker()
	emitter := &mockEmitter{}

	engine := NewEngine(origin, target, tracker, emitter)
	engine.SetOriginPKs(map[string][]string{
		"users":  {"country_code", "id"},
		"orders": {"id"},
	})
	engine.SetOriginFKs(map[string][]entity.FKInfo{
		"orders": {{
			Columns:           []string{"user_id", "user_country_code"},
			ColumnName:        "user_id",
			ReferencedTable:   "users",
			ReferencedColumns: []string{"id", "country_code"},
			ReferencedColumn:  "id",
		}},
	})
	engine.SetTargetTables(map[string]entity.TableInfo{
		"t_users": {
			Name:       "t_users",
			PrimaryKey: []string{"country_code", "id"},
			Columns: []entity.ColumnInfo{
				{Name: "country_code", DataType: "text", IsPrimaryKey: true},
				{Name: "id", DataType: "integer", IsPrimaryKey: true},
				{Name: "name", DataType: "text"},
			},
		},
		"t_orders": {
			Name: "t_orders",
			Columns: []entity.ColumnInfo{
				{Name: "id", DataType: "integer"},
				{Name: "user_country_code", DataType: "text"},
				{Name: "user_id", DataType: "integer"},
			},
		},
	})

	plan := entity.MigrationPlan{
		Steps: []entity.MigrationStep{
			{
				Order: 1,
				TableMapping: entity.TableMapping{
					ID:          "users",
					OriginTable: "users",
					TargetTable: "t_users",
					ColumnMappings: []entity.ColumnMapping{
						{
							OriginColumn: "country_code",
							TargetColumn: "country_code",
							TargetType:   "text",
							HasMismatch:  true,
							TransformRules: []entity.TransformRule{
								{MatchType: "exact", OriginValue: "BR", TargetValue: "BRA"},
								{MatchType: "exact", OriginValue: "US", TargetValue: "USA"},
							},
						},
						{OriginColumn: "id", TargetColumn: "id"},
						{OriginColumn: "name", TargetColumn: "name"},
					},
				},
				OriginRowCount: 2,
				IsLargest:      true,
			},
			{
				Order: 2,
				TableMapping: entity.TableMapping{
					ID:          "orders",
					OriginTable: "orders",
					TargetTable: "t_orders",
					ColumnMappings: []entity.ColumnMapping{
						{OriginColumn: "id", TargetColumn: "id"},
						{OriginColumn: "user_country_code", TargetColumn: "user_country_code"},
						{OriginColumn: "user_id", TargetColumn: "user_id"},
					},
				},
				OriginRowCount: 2,
			},
		},
	}

	err := engine.Execute(context.Background(), plan)
	require.NoError(t, err)
	firstMapped, ok := tracker.Lookup("users", []interface{}{"BR", int64(1)})
	require.True(t, ok)
	assert.Equal(t, []interface{}{"BRA", int64(1)}, firstMapped)
	secondMapped, ok := tracker.Lookup("users", []interface{}{"US", int64(2)})
	require.True(t, ok)
	assert.Equal(t, []interface{}{"USA", int64(2)}, secondMapped)
	require.Len(t, target.insertCallsByTable["t_orders"], 2)

	assert.Equal(t, "BRA", target.insertCallsByTable["t_orders"][0]["user_country_code"])
	assert.Equal(t, int64(1), target.insertCallsByTable["t_orders"][0]["user_id"])
	assert.Equal(t, "USA", target.insertCallsByTable["t_orders"][1]["user_country_code"])
	assert.Equal(t, int64(2), target.insertCallsByTable["t_orders"][1]["user_id"])
}

func TestEngine_UsesDatabaseDefaultUUIDStrategyAndReturnedKeys(t *testing.T) {
	origin := &mockDatabasePort{
		rowsByTable: map[string][]map[string]interface{}{
			"users": {
				{"id": int64(1), "name": "Alice"},
			},
			"orders": {
				{"id": int64(10), "user_id": int64(1)},
			},
		},
	}
	target := &mockDatabasePort{
		returnedPKs: []interface{}{"018f0f61-4f4d-7d6b-9f75-7f5d7a9f5f10"},
	}
	tracker := NewIDTracker()
	emitter := &mockEmitter{}

	engine := NewEngine(origin, target, tracker, emitter)
	engine.SetOriginPKs(map[string][]string{
		"users":  {"id"},
		"orders": {"id"},
	})
	engine.SetOriginFKs(map[string][]entity.FKInfo{
		"orders": {
			{ColumnName: "user_id", ReferencedTable: "users"},
		},
	})
	engine.SetTargetTables(map[string]entity.TableInfo{
		"t_users": {
			Name:       "t_users",
			PrimaryKey: []string{"id"},
			Columns: []entity.ColumnInfo{
				{Name: "id", DataType: "uuid", IsPrimaryKey: true, DefaultValue: stringPtr("uuidv7()")},
				{Name: "name", DataType: "text"},
			},
		},
		"t_orders": {
			Name: "t_orders",
			Columns: []entity.ColumnInfo{
				{Name: "user_id", DataType: "uuid"},
			},
		},
	})
	engine.SetColumnGenerationStrategies(map[string]string{
		"t_users.id": "database_default",
	})

	plan := entity.MigrationPlan{
		Steps: []entity.MigrationStep{
			{
				Order: 1,
				TableMapping: entity.TableMapping{
					ID:          "users",
					OriginTable: "users",
					TargetTable: "t_users",
					ColumnMappings: []entity.ColumnMapping{
						{OriginColumn: "id", TargetColumn: "id", OriginType: "int", TargetType: "uuid"},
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

	err := engine.Execute(context.Background(), plan)
	require.NoError(t, err)
	require.Len(t, target.insertCallsByTable["t_users"], 1)
	assert.NotContains(t, target.insertCallsByTable["t_users"][0], "id")
	assert.Equal(t, "018f0f61-4f4d-7d6b-9f75-7f5d7a9f5f10", target.insertCallsByTable["t_orders"][0]["user_id"])
}

func TestEngine_UsesKeysetPaginationForSingleColumnPrimaryKeys(t *testing.T) {
	origin := &mockDatabasePort{
		rows: []map[string]interface{}{
			{"id": int64(1), "name": "Alice"},
			{"id": int64(2), "name": "Bob"},
			{"id": int64(3), "name": "Carol"},
			{"id": int64(4), "name": "Dave"},
			{"id": int64(5), "name": "Eve"},
		},
	}
	target := &mockDatabasePort{}
	engine := NewEngine(origin, target, NewIDTracker(), &mockEmitter{})
	engine.SetOriginPKs(map[string][]string{"users": {"id"}})
	engine.SetBatchSizes(2, 2)

	plan := entity.MigrationPlan{
		Steps: []entity.MigrationStep{{
			Order: 1,
			TableMapping: entity.TableMapping{
				ID:          "users",
				OriginTable: "users",
				TargetTable: "t_users",
				ColumnMappings: []entity.ColumnMapping{
					{OriginColumn: "id", TargetColumn: "id"},
					{OriginColumn: "name", TargetColumn: "name"},
				},
			},
			OriginRowCount: 5,
		}},
	}

	err := engine.Execute(context.Background(), plan)
	require.NoError(t, err)

	require.Len(t, target.insertCalls, 5)
	require.Len(t, origin.fetchCalls, 4)
	assert.Equal(t, []string{"id"}, origin.fetchCalls[0].OrderBy)
	assert.Empty(t, origin.fetchCalls[0].After)
	assert.Zero(t, origin.fetchCalls[0].Offset)
	assert.Equal(t, []interface{}{int64(2)}, origin.fetchCalls[1].After)
	assert.Zero(t, origin.fetchCalls[1].Offset)
	assert.Equal(t, []interface{}{int64(4)}, origin.fetchCalls[2].After)
	assert.Equal(t, []interface{}{int64(5)}, origin.fetchCalls[3].After)
}

func TestEngine_UsesKeysetPaginationForCompositePrimaryKeys(t *testing.T) {
	origin := &mockDatabasePort{
		rows: []map[string]interface{}{
			{"tenant_id": int64(1), "sku": "a", "name": "first"},
			{"tenant_id": int64(1), "sku": "b", "name": "second"},
			{"tenant_id": int64(2), "sku": "a", "name": "third"},
			{"tenant_id": int64(2), "sku": "c", "name": "fourth"},
		},
	}
	target := &mockDatabasePort{}
	engine := NewEngine(origin, target, NewIDTracker(), &mockEmitter{})
	engine.SetOriginPKs(map[string][]string{"items": {"tenant_id", "sku"}})
	engine.SetBatchSizes(2, 2)

	plan := entity.MigrationPlan{
		Steps: []entity.MigrationStep{{
			Order: 1,
			TableMapping: entity.TableMapping{
				ID:          "items",
				OriginTable: "items",
				TargetTable: "t_items",
				ColumnMappings: []entity.ColumnMapping{
					{OriginColumn: "tenant_id", TargetColumn: "tenant_id"},
					{OriginColumn: "sku", TargetColumn: "sku"},
					{OriginColumn: "name", TargetColumn: "name"},
				},
			},
			OriginRowCount: 4,
		}},
	}

	err := engine.Execute(context.Background(), plan)
	require.NoError(t, err)

	require.Len(t, target.insertCalls, 4)
	assert.Equal(t, "first", target.insertCalls[0]["name"])
	assert.Equal(t, "second", target.insertCalls[1]["name"])
	assert.Equal(t, "third", target.insertCalls[2]["name"])
	assert.Equal(t, "fourth", target.insertCalls[3]["name"])

	require.Len(t, origin.fetchCalls, 3)
	assert.Equal(t, []string{"tenant_id", "sku"}, origin.fetchCalls[0].OrderBy)
	assert.Equal(t, []interface{}{int64(1), "b"}, origin.fetchCalls[1].After)
	assert.Equal(t, []interface{}{int64(2), "c"}, origin.fetchCalls[2].After)
}

func TestEngine_UsesOffsetPaginationWhenOriginTableHasNoPrimaryKey(t *testing.T) {
	origin := &mockDatabasePort{
		rows: []map[string]interface{}{
			{"name": "Alice"},
			{"name": "Bob"},
			{"name": "Carol"},
			{"name": "Dave"},
			{"name": "Eve"},
		},
	}
	target := &mockDatabasePort{}
	engine := NewEngine(origin, target, NewIDTracker(), &mockEmitter{})
	engine.SetBatchSizes(2, 2)

	plan := entity.MigrationPlan{
		Steps: []entity.MigrationStep{{
			Order: 1,
			TableMapping: entity.TableMapping{
				ID:          "logs",
				OriginTable: "logs",
				TargetTable: "t_logs",
				ColumnMappings: []entity.ColumnMapping{
					{OriginColumn: "name", TargetColumn: "name"},
				},
			},
			OriginRowCount: 5,
		}},
	}

	err := engine.Execute(context.Background(), plan)
	require.NoError(t, err)

	require.Len(t, origin.fetchCalls, 4)
	assert.Empty(t, origin.fetchCalls[0].OrderBy)
	assert.Equal(t, 0, origin.fetchCalls[0].Offset)
	assert.Equal(t, 2, origin.fetchCalls[1].Offset)
	assert.Equal(t, 4, origin.fetchCalls[2].Offset)
	assert.Equal(t, 6, origin.fetchCalls[3].Offset)
}

func TestEngine_FetchesOriginPrimaryKeysEvenWhenTheyAreNotMapped(t *testing.T) {
	origin := &mockDatabasePort{
		rowsByTable: map[string][]map[string]interface{}{
			"users": {
				{"id": int64(1), "name": "Alice"},
			},
			"orders": {
				{"id": int64(10), "user_id": int64(1)},
			},
		},
	}
	target := &mockDatabasePort{}
	engine := NewEngine(origin, target, NewIDTracker(), &mockEmitter{})
	engine.SetOriginPKs(map[string][]string{
		"users":  {"id"},
		"orders": {"id"},
	})
	engine.SetOriginFKs(map[string][]entity.FKInfo{
		"orders": {
			{ColumnName: "user_id", ReferencedTable: "users"},
		},
	})
	engine.SetTargetTables(map[string]entity.TableInfo{
		"t_users": {
			Name:       "t_users",
			PrimaryKey: []string{"id"},
			Columns: []entity.ColumnInfo{
				{Name: "id", DataType: "uuid", IsPrimaryKey: true},
				{Name: "name", DataType: "text"},
			},
		},
		"t_orders": {
			Name: "t_orders",
			Columns: []entity.ColumnInfo{
				{Name: "user_id", DataType: "uuid"},
			},
		},
	})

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

	err := engine.Execute(context.Background(), plan)
	require.NoError(t, err)

	require.Len(t, origin.fetchCalls, 4)
	assert.Equal(t, []string{"name", "id"}, origin.fetchCalls[0].Columns)

	insertedID, ok := target.insertCallsByTable["t_users"][0]["id"].(string)
	require.True(t, ok)
	_, err = uuid.Parse(insertedID)
	require.NoError(t, err)
	assert.Equal(t, insertedID, target.insertCallsByTable["t_orders"][0]["user_id"])
}

func TestEngine_UsesBulkLoadMappingsForAppGeneratedSharedTargetDuplicates(t *testing.T) {
	origin := &mockDatabasePort{
		rowsByTable: map[string][]map[string]interface{}{
			"users_a": {
				{"id": int64(1), "email": "alice@example.com"},
				{"id": int64(2), "email": "shared@example.com"},
			},
			"users_b": {},
		},
	}
	target := &mockDatabasePort{
		bulkCommit: func(spec entity.BulkLoadSpec, staged []entity.StagedRow) (entity.BulkLoadResult, error) {
			if len(staged) == 0 {
				return entity.BulkLoadResult{}, nil
			}
			require.NotNil(t, spec.ReconcileConstraint)
			assert.Equal(t, []string{"email"}, spec.ReconcileConstraint.Columns)
			require.Len(t, staged, 2)
			return entity.BulkLoadResult{
				InsertedRows: 1,
				SkippedRows:  1,
				IDMappings: []entity.BulkLoadResolvedID{
					{OriginPKToken: staged[0].OriginPKToken, TargetPK: staged[0].CandidatePK},
					{OriginPKToken: staged[1].OriginPKToken, TargetPK: "existing-user-id"},
				},
			}, nil
		},
	}
	tracker := NewIDTracker()
	engine := NewEngine(origin, target, tracker, &mockEmitter{})
	engine.SetOriginPKs(map[string][]string{
		"users_a": {"id"},
		"users_b": {"id"},
	})
	engine.SetTargetTables(map[string]entity.TableInfo{
		"people": {
			Name:       "people",
			PrimaryKey: []string{"id"},
			Columns: []entity.ColumnInfo{
				{Name: "id", DataType: "uuid", IsPrimaryKey: true},
				{Name: "email", DataType: "text"},
			},
			UniqueConstraints: []entity.UniqueConstraint{
				{ConstraintName: "people_email_key", Columns: []string{"email"}},
			},
		},
	})

	plan := entity.MigrationPlan{
		Steps: []entity.MigrationStep{
			{
				Order: 1,
				TableMapping: entity.TableMapping{
					ID:                  "users_a",
					OriginTable:         "users_a",
					TargetTable:         "people",
					SkipDuplicateErrors: true,
					ColumnMappings: []entity.ColumnMapping{
						{OriginColumn: "email", TargetColumn: "email"},
					},
				},
				OriginRowCount: 2,
				IsLargest:      true,
			},
			{
				Order: 2,
				TableMapping: entity.TableMapping{
					ID:          "users_b",
					OriginTable: "users_b",
					TargetTable: "people",
					ColumnMappings: []entity.ColumnMapping{
						{OriginColumn: "email", TargetColumn: "email"},
					},
				},
				OriginRowCount: 0,
				IsLargest:      false,
			},
		},
	}

	err := engine.Execute(context.Background(), plan)
	require.NoError(t, err)

	firstMapped, ok := tracker.Lookup("users_a", int64(1))
	require.True(t, ok)
	firstUUID, ok := firstMapped.(string)
	require.True(t, ok)
	parsed, err := uuid.Parse(firstUUID)
	require.NoError(t, err)
	assert.Equal(t, uuid.Version(7), parsed.Version())

	secondMapped, ok := tracker.Lookup("users_a", int64(2))
	require.True(t, ok)
	assert.Equal(t, "existing-user-id", secondMapped)
}

func TestEngine_UsesBulkLoadMappingsForDatabaseDefaultSharedTargetDuplicates(t *testing.T) {
	origin := &mockDatabasePort{
		rowsByTable: map[string][]map[string]interface{}{
			"users_a": {
				{"id": int64(1), "email": "alice@example.com"},
				{"id": int64(2), "email": "shared@example.com"},
			},
			"users_b": {},
		},
	}
	target := &mockDatabasePort{
		bulkCommit: func(spec entity.BulkLoadSpec, staged []entity.StagedRow) (entity.BulkLoadResult, error) {
			if len(staged) == 0 {
				return entity.BulkLoadResult{}, nil
			}
			require.NotNil(t, spec.ReconcileConstraint)
			assert.Equal(t, []string{"email"}, spec.ReconcileConstraint.Columns)
			return entity.BulkLoadResult{
				InsertedRows: 1,
				SkippedRows:  1,
				IDMappings: []entity.BulkLoadResolvedID{
					{OriginPKToken: staged[0].OriginPKToken, TargetPK: "generated-user-id"},
					{OriginPKToken: staged[1].OriginPKToken, TargetPK: "existing-user-id"},
				},
			}, nil
		},
	}
	tracker := NewIDTracker()
	engine := NewEngine(origin, target, tracker, &mockEmitter{})
	engine.SetOriginPKs(map[string][]string{
		"users_a": {"id"},
		"users_b": {"id"},
	})
	engine.SetTargetTables(map[string]entity.TableInfo{
		"people": {
			Name:       "people",
			PrimaryKey: []string{"id"},
			Columns: []entity.ColumnInfo{
				{Name: "id", DataType: "uuid", IsPrimaryKey: true, DefaultValue: stringPtr("uuidv7()")},
				{Name: "email", DataType: "text"},
			},
			UniqueConstraints: []entity.UniqueConstraint{
				{ConstraintName: "people_email_key", Columns: []string{"email"}},
			},
		},
	})
	engine.SetColumnGenerationStrategies(map[string]string{
		"people.id": "database_default",
	})

	plan := entity.MigrationPlan{
		Steps: []entity.MigrationStep{
			{
				Order: 1,
				TableMapping: entity.TableMapping{
					ID:                  "users_a",
					OriginTable:         "users_a",
					TargetTable:         "people",
					SkipDuplicateErrors: true,
					ColumnMappings: []entity.ColumnMapping{
						{OriginColumn: "email", TargetColumn: "email"},
					},
				},
				OriginRowCount: 2,
				IsLargest:      true,
			},
			{
				Order: 2,
				TableMapping: entity.TableMapping{
					ID:          "users_b",
					OriginTable: "users_b",
					TargetTable: "people",
					ColumnMappings: []entity.ColumnMapping{
						{OriginColumn: "email", TargetColumn: "email"},
					},
				},
				OriginRowCount: 0,
				IsLargest:      false,
			},
		},
	}

	err := engine.Execute(context.Background(), plan)
	require.NoError(t, err)

	firstMapped, ok := tracker.Lookup("users_a", int64(1))
	require.True(t, ok)
	assert.Equal(t, "generated-user-id", firstMapped)

	secondMapped, ok := tracker.Lookup("users_a", int64(2))
	require.True(t, ok)
	assert.Equal(t, "existing-user-id", secondMapped)

	require.Len(t, target.insertCallsByTable["people"], 2)
	assert.NotContains(t, target.insertCallsByTable["people"][0], "id")
}

func TestEngine_PreservesOriginIDs_SameType(t *testing.T) {
	origin := &mockDatabasePort{
		rowsByTable: map[string][]map[string]interface{}{
			"users": {
				{"id": int64(1), "name": "Alice"},
			},
		},
	}
	target := &mockDatabasePort{}
	engine := NewEngine(origin, target, NewIDTracker(), &mockEmitter{})
	engine.SetOriginPKs(map[string][]string{
		"users": {"id"},
	})
	engine.SetTargetTables(map[string]entity.TableInfo{
		"t_users": {
			Name:       "t_users",
			PrimaryKey: []string{"id"},
			Columns: []entity.ColumnInfo{
				{Name: "id", DataType: "integer", IsPrimaryKey: true},
				{Name: "name", DataType: "text"},
			},
		},
	})
	engine.SetPreserveOriginIDs(true)

	plan := entity.MigrationPlan{
		Steps: []entity.MigrationStep{{
			Order: 1,
			TableMapping: entity.TableMapping{
				ID:          "users",
				OriginTable: "users",
				TargetTable: "t_users",
				ColumnMappings: []entity.ColumnMapping{
					{OriginColumn: "id", TargetColumn: "id", OriginType: "integer", TargetType: "integer"},
					{OriginColumn: "name", TargetColumn: "name"},
				},
			},
			OriginRowCount: 1,
			IsLargest:      false,
		}},
	}

	err := engine.Execute(context.Background(), plan)
	require.NoError(t, err)
	require.Len(t, target.bulkSpecs, 1)
	assert.False(t, target.bulkSpecs[0].NeedsNewPK)
	require.Len(t, target.insertCallsByTable["t_users"], 1)
	assert.Equal(t, int64(1), target.insertCallsByTable["t_users"][0]["id"])
}

func TestEngine_PreservesOriginIDs_CompositePK(t *testing.T) {
	origin := &mockDatabasePort{
		rowsByTable: map[string][]map[string]interface{}{
			"users": {
				{"tenant_id": int64(7), "id": int64(1), "name": "Alice"},
			},
		},
	}
	target := &mockDatabasePort{}
	tracker := NewIDTracker()
	engine := NewEngine(origin, target, tracker, &mockEmitter{})
	engine.SetOriginPKs(map[string][]string{
		"users": {"tenant_id", "id"},
	})
	engine.SetTargetTables(map[string]entity.TableInfo{
		"t_users": {
			Name:       "t_users",
			PrimaryKey: []string{"tenant_id", "id"},
			Columns: []entity.ColumnInfo{
				{Name: "tenant_id", DataType: "integer", IsPrimaryKey: true},
				{Name: "id", DataType: "integer", IsPrimaryKey: true},
				{Name: "name", DataType: "text"},
			},
		},
	})
	engine.SetPreserveOriginIDs(true)

	plan := entity.MigrationPlan{
		Steps: []entity.MigrationStep{{
			Order: 1,
			TableMapping: entity.TableMapping{
				ID:          "users",
				OriginTable: "users",
				TargetTable: "t_users",
				ColumnMappings: []entity.ColumnMapping{
					{OriginColumn: "tenant_id", TargetColumn: "tenant_id", OriginType: "integer", TargetType: "integer"},
					{OriginColumn: "id", TargetColumn: "id", OriginType: "integer", TargetType: "integer"},
					{OriginColumn: "name", TargetColumn: "name"},
				},
			},
			OriginRowCount: 1,
			IsLargest:      false,
		}},
	}

	err := engine.Execute(context.Background(), plan)
	require.NoError(t, err)
	require.Len(t, target.bulkSpecs, 1)
	assert.False(t, target.bulkSpecs[0].NeedsNewPK)

	mapped, ok := tracker.Lookup("users", []interface{}{int64(7), int64(1)})
	require.True(t, ok)
	assert.Equal(t, []interface{}{int64(7), int64(1)}, mapped)
}

func TestEngine_DoesNotPreserve_PKMismatch(t *testing.T) {
	origin := &mockDatabasePort{
		rowsByTable: map[string][]map[string]interface{}{
			"users": {
				{"id": int64(1), "name": "Alice"},
			},
		},
	}
	target := &mockDatabasePort{}
	engine := NewEngine(origin, target, NewIDTracker(), &mockEmitter{})
	engine.SetOriginPKs(map[string][]string{
		"users": {"id"},
	})
	engine.SetTargetTables(map[string]entity.TableInfo{
		"t_users": {
			Name:       "t_users",
			PrimaryKey: []string{"id"},
			Columns: []entity.ColumnInfo{
				{Name: "id", DataType: "bigint", IsPrimaryKey: true, DefaultValue: stringPtr("nextval('t_users_id_seq'::regclass)")},
				{Name: "name", DataType: "text"},
			},
		},
	})
	engine.SetPreserveOriginIDs(true)

	plan := entity.MigrationPlan{
		Steps: []entity.MigrationStep{{
			Order: 1,
			TableMapping: entity.TableMapping{
				ID:          "users",
				OriginTable: "users",
				TargetTable: "t_users",
				ColumnMappings: []entity.ColumnMapping{
					{OriginColumn: "id", TargetColumn: "id", OriginType: "integer", TargetType: "bigint", HasMismatch: true},
					{OriginColumn: "name", TargetColumn: "name"},
				},
			},
			OriginRowCount: 1,
			IsLargest:      false,
		}},
	}

	err := engine.Execute(context.Background(), plan)
	require.NoError(t, err)
	require.Len(t, target.bulkSpecs, 1)
	assert.True(t, target.bulkSpecs[0].NeedsNewPK)
}

func TestEngine_DoesNotPreserve_WhenDisabled(t *testing.T) {
	origin := &mockDatabasePort{
		rowsByTable: map[string][]map[string]interface{}{
			"users": {
				{"id": int64(1), "name": "Alice"},
			},
		},
	}
	target := &mockDatabasePort{}
	engine := NewEngine(origin, target, NewIDTracker(), &mockEmitter{})
	engine.SetOriginPKs(map[string][]string{
		"users": {"id"},
	})
	engine.SetTargetTables(map[string]entity.TableInfo{
		"t_users": {
			Name:       "t_users",
			PrimaryKey: []string{"id"},
			Columns: []entity.ColumnInfo{
				{Name: "id", DataType: "integer", IsPrimaryKey: true, DefaultValue: stringPtr("nextval('t_users_id_seq'::regclass)")},
				{Name: "name", DataType: "text"},
			},
		},
	})
	engine.SetPreserveOriginIDs(false)

	plan := entity.MigrationPlan{
		Steps: []entity.MigrationStep{{
			Order: 1,
			TableMapping: entity.TableMapping{
				ID:          "users",
				OriginTable: "users",
				TargetTable: "t_users",
				ColumnMappings: []entity.ColumnMapping{
					{OriginColumn: "id", TargetColumn: "id", OriginType: "integer", TargetType: "integer"},
					{OriginColumn: "name", TargetColumn: "name"},
				},
			},
			OriginRowCount: 1,
			IsLargest:      false,
		}},
	}

	err := engine.Execute(context.Background(), plan)
	require.NoError(t, err)
	require.Len(t, target.bulkSpecs, 1)
	assert.True(t, target.bulkSpecs[0].NeedsNewPK)
}

func TestEngine_AllowsRecreatedPKWhenSharedPrimaryKeyIsSuppliedByFKRewrite(t *testing.T) {
	origin := &mockDatabasePort{
		rowsByTable: map[string][]map[string]interface{}{
			"empresa": {
				{"id_empresa": int64(1), "nome": "Acme"},
			},
			"empresa_checkin_sequencia": {
				{"empresa_id_empresa": int64(1), "sequencia": int64(7)},
			},
		},
	}
	target := &mockDatabasePort{
		returnedPKs: []interface{}{int64(42)},
	}
	tracker := NewIDTracker()
	engine := NewEngine(origin, target, tracker, &mockEmitter{})
	engine.SetOriginPKs(map[string][]string{
		"empresa":                   {"id_empresa"},
		"empresa_checkin_sequencia": {"empresa_id_empresa"},
	})
	engine.SetOriginFKs(map[string][]entity.FKInfo{
		"empresa_checkin_sequencia": {
			{
				ColumnName:       "empresa_id_empresa",
				ReferencedTable:  "empresa",
				ReferencedColumn: "id_empresa",
			},
		},
	})
	engine.SetTargetTables(map[string]entity.TableInfo{
		"empresa": {
			Name:       "empresa",
			PrimaryKey: []string{"id_empresa"},
			Columns: []entity.ColumnInfo{
				{Name: "id_empresa", DataType: "integer", IsPrimaryKey: true, DefaultValue: stringPtr("nextval('empresa_id_empresa_seq'::regclass)")},
				{Name: "nome", DataType: "text"},
			},
		},
		"empresa_checkin_sequencia": {
			Name:       "empresa_checkin_sequencia",
			PrimaryKey: []string{"empresa_id_empresa"},
			Columns: []entity.ColumnInfo{
				{Name: "empresa_id_empresa", DataType: "integer", IsPrimaryKey: true},
				{Name: "sequencia", DataType: "integer"},
			},
		},
	})

	plan := entity.MigrationPlan{
		Steps: []entity.MigrationStep{
			{
				Order: 1,
				TableMapping: entity.TableMapping{
					ID:          "empresa",
					OriginTable: "empresa",
					TargetTable: "empresa",
					ColumnMappings: []entity.ColumnMapping{
						{OriginColumn: "id_empresa", TargetColumn: "id_empresa", OriginType: "integer", TargetType: "integer"},
						{OriginColumn: "nome", TargetColumn: "nome"},
					},
				},
				OriginRowCount: 1,
				IsLargest:      false,
			},
			{
				Order: 2,
				TableMapping: entity.TableMapping{
					ID:          "empresa_checkin_sequencia",
					OriginTable: "empresa_checkin_sequencia",
					TargetTable: "empresa_checkin_sequencia",
					ColumnMappings: []entity.ColumnMapping{
						{OriginColumn: "empresa_id_empresa", TargetColumn: "empresa_id_empresa", OriginType: "integer", TargetType: "integer"},
						{OriginColumn: "sequencia", TargetColumn: "sequencia", OriginType: "integer", TargetType: "integer"},
					},
				},
				OriginRowCount: 1,
				IsLargest:      false,
			},
		},
	}

	err := engine.Execute(context.Background(), plan)
	require.NoError(t, err)
	require.Len(t, target.bulkSpecs, 2)
	assert.Equal(t, entity.BulkLoadPKGenerationDatabaseDefault, target.bulkSpecs[0].PKGenerationMode)
	assert.Equal(t, entity.BulkLoadPKGenerationNone, target.bulkSpecs[1].PKGenerationMode)
	assert.True(t, target.bulkSpecs[1].NeedsNewPK)
	assert.Contains(t, target.bulkSpecs[1].TargetColumns, "empresa_id_empresa")

	require.Len(t, target.insertCallsByTable["empresa_checkin_sequencia"], 1)
	assert.Equal(t, int64(42), target.insertCallsByTable["empresa_checkin_sequencia"][0]["empresa_id_empresa"])

	mappedChildPK, ok := tracker.Lookup("empresa_checkin_sequencia", int64(1))
	require.True(t, ok)
	assert.Equal(t, int64(42), mappedChildPK)
}

func TestEngine_FailsEarlyWhenRecreatedPKHasNoGenerationSupport(t *testing.T) {
	origin := &mockDatabasePort{
		rowsByTable: map[string][]map[string]interface{}{
			"users": {
				{"id": int64(1), "name": "Alice"},
			},
		},
	}
	target := &mockDatabasePort{}
	engine := NewEngine(origin, target, NewIDTracker(), &mockEmitter{})
	engine.SetOriginPKs(map[string][]string{
		"users": {"id"},
	})
	engine.SetTargetTables(map[string]entity.TableInfo{
		"t_users": {
			Name:       "t_users",
			PrimaryKey: []string{"id"},
			Columns: []entity.ColumnInfo{
				{Name: "id", DataType: "integer", IsPrimaryKey: true},
				{Name: "name", DataType: "text"},
			},
		},
	})

	plan := entity.MigrationPlan{
		Steps: []entity.MigrationStep{{
			Order: 1,
			TableMapping: entity.TableMapping{
				ID:          "users",
				OriginTable: "users",
				TargetTable: "t_users",
				ColumnMappings: []entity.ColumnMapping{
					{OriginColumn: "id", TargetColumn: "id", OriginType: "integer", TargetType: "integer"},
					{OriginColumn: "name", TargetColumn: "name"},
				},
			},
			OriginRowCount: 1,
			IsLargest:      false,
		}},
	}

	err := engine.Execute(context.Background(), plan)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "has no database default/identity generation")
	assert.Empty(t, target.bulkSpecs)
	assert.Empty(t, target.insertCalls)
}

func TestEngine_FailsEarlyWhenDuplicateSkipNeedsNewPKWithoutCoveredUniqueConstraint(t *testing.T) {
	origin := &mockDatabasePort{
		rowsByTable: map[string][]map[string]interface{}{
			"users_a": {
				{"id": int64(1), "email": "alice@example.com"},
			},
			"users_b": {},
		},
	}
	target := &mockDatabasePort{}
	engine := NewEngine(origin, target, NewIDTracker(), &mockEmitter{})
	engine.SetOriginPKs(map[string][]string{
		"users_a": {"id"},
		"users_b": {"id"},
	})
	engine.SetTargetTables(map[string]entity.TableInfo{
		"people": {
			Name:       "people",
			PrimaryKey: []string{"id"},
			Columns: []entity.ColumnInfo{
				{Name: "id", DataType: "uuid", IsPrimaryKey: true},
				{Name: "email", DataType: "text"},
			},
			UniqueConstraints: []entity.UniqueConstraint{
				{ConstraintName: "people_external_id_key", Columns: []string{"external_id"}},
			},
		},
	})

	plan := entity.MigrationPlan{
		Steps: []entity.MigrationStep{
			{
				Order: 1,
				TableMapping: entity.TableMapping{
					ID:                  "users_a",
					OriginTable:         "users_a",
					TargetTable:         "people",
					SkipDuplicateErrors: true,
					ColumnMappings: []entity.ColumnMapping{
						{OriginColumn: "email", TargetColumn: "email"},
					},
				},
				OriginRowCount: 1,
				IsLargest:      true,
			},
			{
				Order: 2,
				TableMapping: entity.TableMapping{
					ID:          "users_b",
					OriginTable: "users_b",
					TargetTable: "people",
					ColumnMappings: []entity.ColumnMapping{
						{OriginColumn: "email", TargetColumn: "email"},
					},
				},
				OriginRowCount: 0,
				IsLargest:      false,
			},
		},
	}

	err := engine.Execute(context.Background(), plan)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "no unique constraint fully covered")
	assert.Empty(t, target.bulkSpecs)
	assert.Empty(t, target.insertCalls)
}

func TestEngine_RewritesPseudoForeignKeyThroughTracker(t *testing.T) {
	origin := &mockDatabasePort{
		rowsByTable: map[string][]map[string]interface{}{
			"customers": {
				{"id": int64(1), "name": "Alice"},
			},
			"orders": {
				{"id": int64(10), "customer_id": int64(1)},
			},
		},
	}
	target := &mockDatabasePort{
		rowsByTable: map[string][]map[string]interface{}{
			"t_customers": {},
		},
	}
	engine := NewEngine(origin, target, NewIDTracker(), &mockEmitter{})
	engine.SetOriginPKs(map[string][]string{
		"customers": {"id"},
		"orders":    {"id"},
	})
	engine.SetTargetTables(map[string]entity.TableInfo{
		"t_customers": {
			Name:       "t_customers",
			PrimaryKey: []string{"id"},
			Columns: []entity.ColumnInfo{
				{Name: "id", DataType: "uuid", IsPrimaryKey: true},
				{Name: "name", DataType: "text"},
			},
		},
		"t_orders": {
			Name: "t_orders",
			Columns: []entity.ColumnInfo{
				{Name: "customer_id", DataType: "uuid", IsNullable: true},
			},
		},
	})

	plan := entity.MigrationPlan{
		Steps: []entity.MigrationStep{
			{
				Order: 1,
				TableMapping: entity.TableMapping{
					ID:          "customers",
					OriginTable: "customers",
					TargetTable: "t_customers",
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
						{OriginColumn: "customer_id", TargetColumn: "customer_id", OriginType: "integer", TargetType: "uuid"},
					},
				},
				OriginRowCount: 1,
				PseudoForeignKeys: []entity.CompiledPseudoFKPlan{{
					IssueID:                "pseudo_fk_partial_tuple:orders:t_orders:orders_customer_fk:customer_id",
					Name:                   "orders_customer_fk",
					TargetTable:            "t_orders",
					LocalTargetColumns:     []string{"customer_id"},
					LocalOriginColumns:     []string{"customer_id"},
					ReferencedTargetTable:  "t_customers",
					ReferencedTargetPK:     []string{"id"},
					ReferencedOriginTables: []string{"customers"},
					OnMissingAction:        entity.PseudoFKOnMissingKeepOld,
				}},
			},
		},
	}

	err := engine.Execute(context.Background(), plan)
	require.NoError(t, err)
	require.Len(t, target.insertCallsByTable["t_customers"], 1)
	require.Len(t, target.insertCallsByTable["t_orders"], 1)

	insertedCustomerID, ok := target.insertCallsByTable["t_customers"][0]["id"].(string)
	require.True(t, ok)
	assert.Equal(t, insertedCustomerID, target.insertCallsByTable["t_orders"][0]["customer_id"])
}

func TestEngine_RewritesPseudoForeignKeyWithReferencedOriginPKOrder(t *testing.T) {
	origin := &mockDatabasePort{
		rowsByTable: map[string][]map[string]interface{}{
			"customer_accounts": {
				{"account_tenant_id": int64(7), "account_id": int64(1)},
			},
			"orders": {
				{"id": int64(10), "customer_account_id": int64(1), "customer_tenant_id": int64(7)},
			},
		},
	}
	target := &mockDatabasePort{
		rowsByTable: map[string][]map[string]interface{}{
			"t_accounts": {},
		},
		bulkCommit: func(spec entity.BulkLoadSpec, staged []entity.StagedRow) (entity.BulkLoadResult, error) {
			result := entity.BulkLoadResult{InsertedRows: int64(len(staged))}
			if spec.TargetTable != "t_accounts" {
				return result, nil
			}
			for _, row := range staged {
				result.IDMappings = append(result.IDMappings, entity.BulkLoadResolvedID{
					OriginPKToken: row.OriginPKToken,
					TargetPK:      []interface{}{"acct-1", "tenant-7"},
				})
			}
			return result, nil
		},
	}
	engine := NewEngine(origin, target, NewIDTracker(), &mockEmitter{})
	engine.SetOriginPKs(map[string][]string{
		"customer_accounts": {"account_tenant_id", "account_id"},
		"orders":            {"id"},
	})
	engine.SetTargetTables(map[string]entity.TableInfo{
		"t_accounts": {
			Name:       "t_accounts",
			PrimaryKey: []string{"account_id", "tenant_id"},
			Columns: []entity.ColumnInfo{
				{Name: "account_id", DataType: "text", IsPrimaryKey: true},
				{Name: "tenant_id", DataType: "text", IsPrimaryKey: true},
			},
		},
		"t_orders": {
			Name: "t_orders",
			Columns: []entity.ColumnInfo{
				{Name: "account_id", DataType: "text", IsNullable: true},
				{Name: "tenant_id", DataType: "text", IsNullable: true},
			},
		},
	})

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
			{Name: "customer_accounts", RowCount: 1, PrimaryKey: []string{"account_tenant_id", "account_id"}},
			{Name: "orders", RowCount: 1, PrimaryKey: []string{"id"}},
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

	err = engine.Execute(context.Background(), plan)
	require.NoError(t, err)
	require.Len(t, target.insertCallsByTable["t_orders"], 1)
	assert.Equal(t, "acct-1", target.insertCallsByTable["t_orders"][0]["account_id"])
	assert.Equal(t, "tenant-7", target.insertCallsByTable["t_orders"][0]["tenant_id"])
}

func TestEngine_SetsPseudoForeignKeyToNullWhenMissingTargetRow(t *testing.T) {
	origin := &mockDatabasePort{
		rowsByTable: map[string][]map[string]interface{}{
			"orders": {
				{"id": int64(10), "customer_id": int64(999)},
			},
		},
	}
	target := &mockDatabasePort{
		rowsByTable: map[string][]map[string]interface{}{
			"t_customers": {},
		},
	}
	engine := NewEngine(origin, target, NewIDTracker(), &mockEmitter{})
	engine.SetOriginPKs(map[string][]string{
		"orders": {"id"},
	})
	engine.SetTargetTables(map[string]entity.TableInfo{
		"t_customers": {
			Name:       "t_customers",
			PrimaryKey: []string{"id"},
			Columns: []entity.ColumnInfo{
				{Name: "id", DataType: "integer", IsPrimaryKey: true},
			},
		},
		"t_orders": {
			Name: "t_orders",
			Columns: []entity.ColumnInfo{
				{Name: "customer_id", DataType: "integer", IsNullable: true},
			},
		},
	})

	plan := entity.MigrationPlan{
		Steps: []entity.MigrationStep{{
			Order: 1,
			TableMapping: entity.TableMapping{
				ID:          "orders",
				OriginTable: "orders",
				TargetTable: "t_orders",
				ColumnMappings: []entity.ColumnMapping{
					{OriginColumn: "customer_id", TargetColumn: "customer_id", OriginType: "integer", TargetType: "integer"},
				},
			},
			OriginRowCount: 1,
			PseudoForeignKeys: []entity.CompiledPseudoFKPlan{{
				IssueID:               "pseudo_fk_partial_tuple:orders:t_orders:orders_customer_fk:customer_id",
				Name:                  "orders_customer_fk",
				TargetTable:           "t_orders",
				LocalTargetColumns:    []string{"customer_id"},
				LocalOriginColumns:    []string{"customer_id"},
				ReferencedTargetTable: "t_customers",
				ReferencedTargetPK:    []string{"id"},
				OnMissingAction:       entity.PseudoFKOnMissingSetNull,
			}},
		}},
	}

	err := engine.Execute(context.Background(), plan)
	require.NoError(t, err)
	require.Len(t, target.insertCallsByTable["t_orders"], 1)
	assert.Nil(t, target.insertCallsByTable["t_orders"][0]["customer_id"])
}

func TestEngine_AppliesPseudoForeignKeyPartialTupleResolution(t *testing.T) {
	origin := &mockDatabasePort{
		rowsByTable: map[string][]map[string]interface{}{
			"orders": {
				{"id": int64(10), "company_id": int64(1), "customer_id": nil},
			},
		},
	}
	target := &mockDatabasePort{}
	engine := NewEngine(origin, target, NewIDTracker(), &mockEmitter{})
	engine.SetOriginPKs(map[string][]string{
		"orders": {"id"},
	})
	engine.SetTargetTables(map[string]entity.TableInfo{
		"t_accounts": {
			Name:       "t_accounts",
			PrimaryKey: []string{"company_id", "customer_id"},
			Columns: []entity.ColumnInfo{
				{Name: "company_id", DataType: "integer", IsPrimaryKey: true},
				{Name: "customer_id", DataType: "integer", IsPrimaryKey: true},
			},
		},
		"t_orders": {
			Name: "t_orders",
			Columns: []entity.ColumnInfo{
				{Name: "company_id", DataType: "integer", IsNullable: true},
				{Name: "customer_id", DataType: "integer", IsNullable: true},
			},
		},
	})

	plan := entity.MigrationPlan{
		Steps: []entity.MigrationStep{{
			Order: 1,
			TableMapping: entity.TableMapping{
				ID:          "orders",
				OriginTable: "orders",
				TargetTable: "t_orders",
				ColumnMappings: []entity.ColumnMapping{
					{OriginColumn: "company_id", TargetColumn: "company_id", OriginType: "integer", TargetType: "integer"},
					{OriginColumn: "customer_id", TargetColumn: "customer_id", OriginType: "integer", TargetType: "integer"},
				},
			},
			OriginRowCount: 1,
			PseudoForeignKeys: []entity.CompiledPseudoFKPlan{{
				IssueID:               "pseudo_fk_partial_tuple:orders:t_orders:orders_account_fk:company_id\x00customer_id",
				Name:                  "orders_account_fk",
				TargetTable:           "t_orders",
				LocalTargetColumns:    []string{"company_id", "customer_id"},
				LocalOriginColumns:    []string{"company_id", "customer_id"},
				ReferencedTargetTable: "t_accounts",
				ReferencedTargetPK:    []string{"company_id", "customer_id"},
				OnMissingAction:       entity.PseudoFKOnMissingKeepOld,
				PartialNullResolution: entity.ValidationResolutionNullTuple,
			}},
		}},
	}

	err := engine.Execute(context.Background(), plan)
	require.NoError(t, err)
	require.Len(t, target.insertCallsByTable["t_orders"], 1)
	assert.Nil(t, target.insertCallsByTable["t_orders"][0]["company_id"])
	assert.Nil(t, target.insertCallsByTable["t_orders"][0]["customer_id"])
}

func stringPtr(value string) *string {
	return &value
}
