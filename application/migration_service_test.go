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
	driverName          string
	rows                []map[string]interface{}
	rowsByTable         map[string][]map[string]interface{}
	insertPK            int64
	insertErr           error
	inserts             []map[string]interface{}
	insertsByTable      map[string][]map[string]interface{}
	fetchCalls          []port.FetchRowsRequest
	fetchCallTables     []string
	duplicateCountCalls []duplicateCountCall
	countDuplicatesFunc func(ctx context.Context, table1 string, cols1 []string, table2 string, cols2 []string) (int64, error)
	beginTxCalls        int
	commitTxCalls       int
	rollbackTxCalls     int
	appliedSchemaPlans  []entity.SchemaChangePlan
	applySchemaErr      error
}

type duplicateCountCall struct {
	table1 string
	cols1  []string
	table2 string
	cols2  []string
}

func (m *mockDB) Driver() string {
	if m.driverName != "" {
		return m.driverName
	}
	return "postgres"
}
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
	m.fetchCallTables = append(m.fetchCallTables, table)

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
	m.duplicateCountCalls = append(m.duplicateCountCalls, duplicateCountCall{
		table1: table1,
		cols1:  append([]string(nil), cols1...),
		table2: table2,
		cols2:  append([]string(nil), cols2...),
	})
	if m.countDuplicatesFunc != nil {
		return m.countDuplicatesFunc(ctx, table1, cols1, table2, cols2)
	}
	return 0, nil
}
func (m *mockDB) DisableFKChecks(ctx context.Context) error { return nil }
func (m *mockDB) EnableFKChecks(ctx context.Context) error  { return nil }
func (m *mockDB) BeginTx(ctx context.Context) error {
	m.beginTxCalls++
	return nil
}
func (m *mockDB) CommitTx(ctx context.Context) error {
	m.commitTxCalls++
	return nil
}
func (m *mockDB) RollbackTx(ctx context.Context) error {
	m.rollbackTxCalls++
	return nil
}
func (m *mockDB) RenderSchemaPlan(live *entity.SchemaInfo, draft entity.TargetSchemaDraft, plan entity.SchemaChangePlan) (entity.SchemaChangePlan, error) {
	return plan, nil
}
func (m *mockDB) ApplySchemaPlan(ctx context.Context, plan entity.SchemaChangePlan) error {
	if m.applySchemaErr != nil {
		return m.applySchemaErr
	}
	m.appliedSchemaPlans = append(m.appliedSchemaPlans, plan)
	return nil
}
func (m *mockDB) RollbackSchemaPlan(ctx context.Context, plan entity.SchemaChangePlan) error {
	return nil
}

type validationMockDB struct {
	mockDB
	countWhere map[string]int64
	rowCounts  map[string]int64
}

func (m *validationMockDB) CountWhere(ctx context.Context, table, condition string) (int64, error) {
	if m.countWhere != nil {
		if count, ok := m.countWhere[table+":"+condition]; ok {
			return count, nil
		}
	}
	return m.mockDB.CountWhere(ctx, table, condition)
}

func (m *validationMockDB) GetRowCount(ctx context.Context, table string) (int64, error) {
	if m.rowCounts != nil {
		if count, ok := m.rowCounts[table]; ok {
			return count, nil
		}
	}
	return m.mockDB.GetRowCount(ctx, table)
}

func emittedLogMessages(emitter *event.MockEmitter) []string {
	messages := make([]string, 0, len(emittedLogs(emitter)))
	for _, entry := range emittedLogs(emitter) {
		messages = append(messages, entry.Message)
	}
	return messages
}

func emittedLogs(emitter *event.MockEmitter) []entity.LogEntry {
	logs := make([]entity.LogEntry, 0, len(emitter.Events))
	for _, entry := range emitter.Events {
		if entry.Name != "migration:log" {
			continue
		}
		logEntry, ok := entry.Data.(entity.LogEntry)
		if !ok {
			continue
		}
		logs = append(logs, logEntry)
	}
	return logs
}

func emittedValidationProgress(emitter *event.MockEmitter) []entity.ValidationProgress {
	progressEvents := make([]entity.ValidationProgress, 0, len(emitter.Events))
	for _, entry := range emitter.Events {
		if entry.Name != "validation:progress" {
			continue
		}
		progress, ok := entry.Data.(entity.ValidationProgress)
		if !ok {
			continue
		}
		progressEvents = append(progressEvents, progress)
	}
	return progressEvents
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

	plan, err := svc.BuildPlan(context.Background(), mappings, schema, &entity.SchemaInfo{}, entity.TargetSchemaDraft{}, nil)
	require.NoError(t, err)

	require.Len(t, plan.Steps, 2)
	// Users should come before orders (FK dependency)
	assert.Equal(t, "users", plan.Steps[0].TableMapping.OriginTable)
	assert.Equal(t, "orders", plan.Steps[1].TableMapping.OriginTable)
}

func TestMigrationService_BuildPlan_PseudoFKAmbiguityUsesTargetKeyProjection(t *testing.T) {
	origin := &mockDB{
		countDuplicatesFunc: func(ctx context.Context, table1 string, cols1 []string, table2 string, cols2 []string) (int64, error) {
			assert.Equal(t, "accounts_a", table1)
			assert.Equal(t, []string{"legacy_account_id", "legacy_tenant_id"}, cols1)
			assert.Equal(t, "accounts_b", table2)
			assert.Equal(t, []string{"id", "tenant_id"}, cols2)
			return 0, nil
		},
	}
	emitter := event.NewMockEmitter()
	svc := NewMigrationService(origin, &mockDB{}, emitter)

	mappings, schema, draft := compositePseudoFKAmbiguityFixture()

	_, err := svc.BuildPlan(context.Background(), mappings, schema, &entity.SchemaInfo{}, draft, nil)
	require.NoError(t, err)
	require.Len(t, origin.duplicateCountCalls, 1)
	assert.Equal(t, []string{"legacy_account_id", "legacy_tenant_id"}, origin.duplicateCountCalls[0].cols1)
	assert.Equal(t, []string{"id", "tenant_id"}, origin.duplicateCountCalls[0].cols2)
}

func TestMigrationService_BuildPlan_PseudoFKAmbiguityRejectsProjectedCollisions(t *testing.T) {
	origin := &mockDB{
		countDuplicatesFunc: func(ctx context.Context, table1 string, cols1 []string, table2 string, cols2 []string) (int64, error) {
			assert.Equal(t, "accounts_a", table1)
			assert.Equal(t, []string{"legacy_account_id", "legacy_tenant_id"}, cols1)
			assert.Equal(t, "accounts_b", table2)
			assert.Equal(t, []string{"id", "tenant_id"}, cols2)
			return 1, nil
		},
	}
	emitter := event.NewMockEmitter()
	svc := NewMigrationService(origin, &mockDB{}, emitter)

	mappings, schema, draft := compositePseudoFKAmbiguityFixture()

	_, err := svc.BuildPlan(context.Background(), mappings, schema, &entity.SchemaInfo{}, draft, nil)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "is ambiguous")
}

func TestMigrationService_ReviewTriggersFlagsRenamedDependencies(t *testing.T) {
	origin := &mockDB{driverName: "postgres"}
	target := &mockDB{driverName: "postgres"}
	svc := NewMigrationService(origin, target, event.NewMockEmitter())

	originSchema := &entity.SchemaInfo{
		Tables: []entity.TableInfo{
			{Name: "users", Columns: []entity.ColumnInfo{{Name: "full_name"}}},
		},
	}
	targetSchema := &entity.SchemaInfo{}
	mappings := []entity.TableMapping{{
		ID:          "users",
		OriginTable: "users",
		TargetTable: "app_users",
		ColumnMappings: []entity.ColumnMapping{
			{OriginColumn: "full_name", TargetColumn: "display_name"},
		},
	}}
	draft := entity.TargetSchemaDraft{
		Tables: []entity.TargetTableDraft{{
			Name: "app_users",
			Columns: []entity.TargetColumnDraft{
				{Name: "display_name", DataType: "text"},
			},
		}},
	}
	triggers := []entity.TriggerMigration{{
		ID:             "users-trigger",
		Name:           "users_before_insert",
		OriginTable:    "users",
		Timing:         "BEFORE",
		Events:         []string{"INSERT"},
		Level:          "ROW",
		Keep:           true,
		SourceSQL:      "CREATE OR REPLACE FUNCTION public.audit_users() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN NEW.full_name := trim(NEW.full_name); RETURN NEW; END; $$; CREATE TRIGGER users_before_insert BEFORE INSERT ON users FOR EACH ROW EXECUTE FUNCTION public.audit_users();",
		SQL:            "CREATE OR REPLACE FUNCTION public.audit_users() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN NEW.full_name := trim(NEW.full_name); RETURN NEW; END; $$; CREATE TRIGGER users_before_insert BEFORE INSERT ON users FOR EACH ROW EXECUTE FUNCTION public.audit_users();",
		FunctionName:   "audit_users",
		FunctionSchema: "public",
	}}

	result, err := svc.ReviewTriggers(context.Background(), triggers, mappings, originSchema, targetSchema, draft)
	require.NoError(t, err)
	require.Len(t, result.Reviews, 1)
	assert.True(t, result.Reviews[0].Blocking)
	assert.False(t, result.Reviews[0].Compatible)

	issues := result.Reviews[0].Issues
	require.Len(t, issues, 2)
	assert.Equal(t, "stale_column_reference", issues[0].Code)
	assert.Equal(t, "stale_on_table_reference", issues[1].Code)
}

func TestMigrationService_ReviewTriggersRunsPostgresProofWhenCompatible(t *testing.T) {
	origin := &mockDB{driverName: "postgres"}
	target := &mockDB{driverName: "postgres"}
	svc := NewMigrationService(origin, target, event.NewMockEmitter())

	originSchema := &entity.SchemaInfo{
		Tables: []entity.TableInfo{
			{Name: "users", Columns: []entity.ColumnInfo{{Name: "display_name"}}},
		},
	}
	targetSchema := &entity.SchemaInfo{
		Tables: []entity.TableInfo{{Name: "app_users"}},
	}
	mappings := []entity.TableMapping{{
		ID:          "users",
		OriginTable: "users",
		TargetTable: "app_users",
		ColumnMappings: []entity.ColumnMapping{
			{OriginColumn: "display_name", TargetColumn: "display_name"},
		},
	}}
	draft := entity.TargetSchemaDraft{
		Tables: []entity.TargetTableDraft{{
			Name: "app_users",
			Columns: []entity.TargetColumnDraft{
				{Name: "display_name", DataType: "text"},
			},
		}},
	}
	triggerSQL := "CREATE OR REPLACE FUNCTION public.audit_users() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN NEW.display_name := trim(NEW.display_name); RETURN NEW; END; $$; CREATE TRIGGER users_before_insert BEFORE INSERT ON app_users FOR EACH ROW EXECUTE FUNCTION public.audit_users();"
	triggers := []entity.TriggerMigration{{
		ID:             "users-trigger",
		Name:           "users_before_insert",
		OriginTable:    "users",
		Timing:         "BEFORE",
		Events:         []string{"INSERT"},
		Level:          "ROW",
		Keep:           true,
		SourceSQL:      triggerSQL,
		SQL:            triggerSQL,
		FunctionName:   "audit_users",
		FunctionSchema: "public",
	}}

	result, err := svc.ReviewTriggers(context.Background(), triggers, mappings, originSchema, targetSchema, draft)
	require.NoError(t, err)
	require.Len(t, result.Reviews, 1)
	assert.False(t, result.Reviews[0].Blocking)
	assert.True(t, result.Reviews[0].Compatible)
	assert.Equal(t, entity.TriggerProofPassed, result.Reviews[0].ProofStatus)
	assert.Equal(t, 1, target.beginTxCalls)
	assert.Equal(t, 1, target.rollbackTxCalls)
	require.Len(t, target.appliedSchemaPlans, 1)
	assert.Equal(t, []string{triggerSQL}, target.appliedSchemaPlans[0].ForwardSQL)
}

func TestMigrationService_ExecuteAppliesCompatibleTriggersAfterDataMigration(t *testing.T) {
	origin := &mockDB{driverName: "mysql"}
	target := &mockDB{driverName: "mysql"}
	svc := NewMigrationService(origin, target, event.NewMockEmitter())

	triggerSQL := "CREATE TRIGGER `users_before_insert` BEFORE INSERT ON `app_users` FOR EACH ROW SET NEW.display_name = TRIM(NEW.display_name)"
	plan := entity.MigrationPlan{
		Steps: []entity.MigrationStep{{
			Order:     1,
			IsLargest: true,
			TableMapping: entity.TableMapping{
				ID:          "users",
				OriginTable: "users",
				TargetTable: "app_users",
				ColumnMappings: []entity.ColumnMapping{
					{OriginColumn: "display_name", TargetColumn: "display_name"},
				},
			},
		}},
		Triggers: []entity.TriggerMigration{{
			ID:          "users-trigger",
			Name:        "users_before_insert",
			OriginTable: "users",
			TargetTable: "app_users",
			Timing:      "BEFORE",
			Events:      []string{"INSERT"},
			Level:       "ROW",
			Keep:        true,
			SourceSQL:   triggerSQL,
			SQL:         triggerSQL,
		}},
	}
	originSchema := &entity.SchemaInfo{
		Tables: []entity.TableInfo{{
			Name:       "users",
			PrimaryKey: []string{"id"},
			Columns: []entity.ColumnInfo{
				{Name: "id", IsPrimaryKey: true},
				{Name: "display_name"},
			},
		}},
	}
	targetSchema := &entity.SchemaInfo{
		Tables: []entity.TableInfo{{
			Name:       "app_users",
			PrimaryKey: []string{"id"},
			Columns: []entity.ColumnInfo{
				{Name: "id", IsPrimaryKey: true},
				{Name: "display_name"},
			},
		}},
	}

	err := svc.Execute(context.Background(), plan, entity.SchemaChangePlan{}, originSchema, targetSchema, entity.MigrationConfig{
		PreserveOriginIDs: true,
	})
	require.NoError(t, err)
	require.Len(t, target.appliedSchemaPlans, 1)
	assert.Equal(t, []string{triggerSQL}, target.appliedSchemaPlans[0].ForwardSQL)
}

func compositePseudoFKAmbiguityFixture() ([]entity.TableMapping, *entity.SchemaInfo, entity.TargetSchemaDraft) {
	mappings := []entity.TableMapping{
		{
			ID:          "accounts_a",
			OriginTable: "accounts_a",
			TargetTable: "t_accounts",
			ColumnMappings: []entity.ColumnMapping{
				{OriginColumn: "legacy_tenant_id", TargetColumn: "tenant_id"},
				{OriginColumn: "legacy_account_id", TargetColumn: "account_id"},
			},
		},
		{
			ID:          "accounts_b",
			OriginTable: "accounts_b",
			TargetTable: "t_accounts",
			ColumnMappings: []entity.ColumnMapping{
				{OriginColumn: "id", TargetColumn: "account_id"},
				{OriginColumn: "tenant_id", TargetColumn: "tenant_id"},
			},
		},
		{
			ID:          "orders",
			OriginTable: "orders",
			TargetTable: "t_orders",
			ColumnMappings: []entity.ColumnMapping{
				{OriginColumn: "account_id", TargetColumn: "account_id"},
				{OriginColumn: "tenant_id", TargetColumn: "tenant_id"},
			},
		},
	}
	schema := &entity.SchemaInfo{
		Tables: []entity.TableInfo{
			{Name: "accounts_a", RowCount: 1, PrimaryKey: []string{"legacy_tenant_id", "legacy_account_id"}},
			{Name: "accounts_b", RowCount: 1, PrimaryKey: []string{"id", "tenant_id"}},
			{Name: "orders", RowCount: 1, PrimaryKey: []string{"id"}},
		},
	}
	draft := entity.TargetSchemaDraft{
		Tables: []entity.TargetTableDraft{
			{
				Name:       "t_accounts",
				PrimaryKey: []string{"account_id", "tenant_id"},
				Columns: []entity.TargetColumnDraft{
					{Name: "account_id", DataType: "integer", IsPrimaryKey: true},
					{Name: "tenant_id", DataType: "integer", IsPrimaryKey: true},
				},
			},
			{
				Name: "t_orders",
				Columns: []entity.TargetColumnDraft{
					{Name: "account_id", DataType: "integer", IsNullable: true},
					{Name: "tenant_id", DataType: "integer", IsNullable: true},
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

	return mappings, schema, draft
}

func TestMigrationService_ValidateData_SkipsPseudoValidationWhenDraftHasNoPseudoFKs(t *testing.T) {
	origin := &validationMockDB{
		countWhere: map[string]int64{
			"a:created_at IS NULL": 1,
		},
	}
	target := &mockDB{}
	emitter := event.NewMockEmitter()

	svc := NewMigrationService(origin, target, emitter)

	originSchema := &entity.SchemaInfo{
		Tables: []entity.TableInfo{
			{
				Name:     "a",
				RowCount: 1,
				ForeignKeys: []entity.FKInfo{
					{ColumnName: "b_id", ReferencedTable: "b"},
				},
			},
			{
				Name:     "b",
				RowCount: 1,
				ForeignKeys: []entity.FKInfo{
					{ColumnName: "a_id", ReferencedTable: "a"},
				},
			},
		},
	}
	mappings := []entity.TableMapping{
		{
			ID:          "a",
			OriginTable: "a",
			TargetTable: "t_a",
			ColumnMappings: []entity.ColumnMapping{
				{OriginColumn: "id", TargetColumn: "id", OriginType: "int", TargetType: "int"},
				{OriginColumn: "created_at", TargetColumn: "created_at", OriginType: "date", TargetType: "date"},
			},
		},
		{
			ID:          "b",
			OriginTable: "b",
			TargetTable: "t_b",
			ColumnMappings: []entity.ColumnMapping{
				{OriginColumn: "id", TargetColumn: "id", OriginType: "int", TargetType: "int"},
			},
		},
	}
	draft := entity.TargetSchemaDraft{
		Tables: []entity.TargetTableDraft{
			{
				Name:       "t_a",
				PrimaryKey: []string{"id"},
				Columns: []entity.TargetColumnDraft{
					{Name: "id", DataType: "integer", IsPrimaryKey: true},
					{Name: "created_at", DataType: "date", IsNullable: false},
				},
			},
			{
				Name:       "t_b",
				PrimaryKey: []string{"id"},
				Columns: []entity.TargetColumnDraft{
					{Name: "id", DataType: "integer", IsPrimaryKey: true},
				},
			},
		},
	}

	result, err := svc.ValidateData(context.Background(), mappings, originSchema, &entity.SchemaInfo{}, draft, entity.ValidationOptions{})
	require.NoError(t, err)
	require.NotNil(t, result)
	require.Len(t, result.Issues, 1)
	assert.Equal(t, "null_not_null", result.Issues[0].IssueType)
	assert.Equal(t, int64(1), result.Issues[0].AffectedRows)
}

func TestMigrationService_ValidateData_AllowsPseudoFKFallbackWhenReferencedTargetTableIsDraftOnly(t *testing.T) {
	origin := &validationMockDB{
		mockDB: mockDB{
			rowsByTable: map[string][]map[string]interface{}{
				"usuario": {
					{"id_usuario": int64(1)},
				},
				"empresa_checkin": {
					{"id": int64(10), "id_usuario_atualizacao": int64(1)},
				},
			},
		},
	}
	target := &mockDB{}
	emitter := event.NewMockEmitter()

	svc := NewMigrationService(origin, target, emitter)

	originSchema := &entity.SchemaInfo{
		Tables: []entity.TableInfo{
			{
				Name:       "usuario",
				RowCount:   1,
				PrimaryKey: []string{"id_usuario"},
			},
			{
				Name:       "empresa_checkin",
				RowCount:   1,
				PrimaryKey: []string{"id"},
			},
		},
	}
	targetSchema := &entity.SchemaInfo{}
	mappings := []entity.TableMapping{
		{
			ID:          "usuario",
			OriginTable: "usuario",
			TargetTable: "usuario",
			ColumnMappings: []entity.ColumnMapping{
				{OriginColumn: "id_usuario", TargetColumn: "id_usuario", OriginType: "int", TargetType: "int"},
			},
		},
		{
			ID:          "empresa_checkin",
			OriginTable: "empresa_checkin",
			TargetTable: "empresa_checkin",
			ColumnMappings: []entity.ColumnMapping{
				{OriginColumn: "id", TargetColumn: "id", OriginType: "int", TargetType: "int"},
				{OriginColumn: "id_usuario_atualizacao", TargetColumn: "id_usuario_atualizacao", OriginType: "int", TargetType: "int"},
			},
		},
	}
	draft := entity.TargetSchemaDraft{
		Tables: []entity.TargetTableDraft{
			{
				Name:       "usuario",
				PrimaryKey: []string{"id_usuario"},
				Columns: []entity.TargetColumnDraft{
					{Name: "id_usuario", DataType: "integer", IsPrimaryKey: true},
				},
			},
			{
				Name:       "empresa_checkin",
				PrimaryKey: []string{"id"},
				Columns: []entity.TargetColumnDraft{
					{Name: "id", DataType: "integer", IsPrimaryKey: true},
					{Name: "id_usuario_atualizacao", DataType: "integer", IsNullable: true},
				},
				PseudoForeignKeys: []entity.TargetPseudoFKDraft{
					{
						Name:            "empresa_checkin_pseudo_fk_1",
						Columns:         []string{"id_usuario_atualizacao"},
						ReferencedTable: "usuario",
						OnMissingAction: entity.PseudoFKOnMissingKeepOld,
					},
				},
			},
		},
	}

	result, err := svc.ValidateData(context.Background(), mappings, originSchema, targetSchema, draft, entity.ValidationOptions{})
	require.NoError(t, err)
	require.NotNil(t, result)
	require.Len(t, result.Issues, 0)
	require.NotEmpty(t, origin.fetchCalls)
	for _, call := range origin.fetchCalls {
		assert.Equal(t, pseudoFKValidationBatchSize, call.Limit)
	}
	require.Len(t, target.fetchCalls, 0)
	assert.Contains(t, emittedLogMessages(emitter), "Scanning empresa_checkin -> empresa_checkin for pseudo foreign keys: empresa_checkin_pseudo_fk_1")
}

func TestMigrationService_ValidateData_MatchesPseudoFKOriginTuplesInReferencedOriginPKOrder(t *testing.T) {
	origin := &validationMockDB{
		mockDB: mockDB{
			rowsByTable: map[string][]map[string]interface{}{
				"customer_accounts": {
					{"account_tenant_id": int64(7), "account_id": int64(1)},
				},
				"orders": {
					{"id": int64(10), "customer_account_id": int64(1), "customer_tenant_id": int64(7)},
				},
			},
		},
	}
	target := &mockDB{}
	emitter := event.NewMockEmitter()

	svc := NewMigrationService(origin, target, emitter)

	originSchema := &entity.SchemaInfo{
		Tables: []entity.TableInfo{
			{
				Name:       "customer_accounts",
				RowCount:   1,
				PrimaryKey: []string{"account_tenant_id", "account_id"},
			},
			{
				Name:       "orders",
				RowCount:   1,
				PrimaryKey: []string{"id"},
			},
		},
	}
	mappings := []entity.TableMapping{
		{
			ID:          "customer_accounts",
			OriginTable: "customer_accounts",
			TargetTable: "t_accounts",
			ColumnMappings: []entity.ColumnMapping{
				{OriginColumn: "account_tenant_id", TargetColumn: "tenant_id", OriginType: "int", TargetType: "int"},
				{OriginColumn: "account_id", TargetColumn: "account_id", OriginType: "int", TargetType: "int"},
			},
		},
		{
			ID:          "orders",
			OriginTable: "orders",
			TargetTable: "t_orders",
			ColumnMappings: []entity.ColumnMapping{
				{OriginColumn: "customer_account_id", TargetColumn: "account_id", OriginType: "int", TargetType: "int"},
				{OriginColumn: "customer_tenant_id", TargetColumn: "tenant_id", OriginType: "int", TargetType: "int"},
			},
		},
	}
	draft := entity.TargetSchemaDraft{
		Tables: []entity.TargetTableDraft{
			{
				Name:       "t_accounts",
				PrimaryKey: []string{"account_id", "tenant_id"},
				Columns: []entity.TargetColumnDraft{
					{Name: "account_id", DataType: "integer", IsPrimaryKey: true},
					{Name: "tenant_id", DataType: "integer", IsPrimaryKey: true},
				},
			},
			{
				Name: "t_orders",
				Columns: []entity.TargetColumnDraft{
					{Name: "account_id", DataType: "integer", IsNullable: true},
					{Name: "tenant_id", DataType: "integer", IsNullable: true},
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

	result, err := svc.ValidateData(context.Background(), mappings, originSchema, &entity.SchemaInfo{}, draft, entity.ValidationOptions{})
	require.NoError(t, err)
	require.NotNil(t, result)
	require.Len(t, result.Issues, 0)
}

func TestMigrationService_ValidateData_FindsBlockingTransformAndTargetValueIssues(t *testing.T) {
	origin := &validationMockDB{
		mockDB: mockDB{
			rowsByTable: map[string][]map[string]interface{}{
				"orders": {
					{
						"id":          int64(1),
						"status_text": "maybe",
						"external_id": "not-a-uuid",
						"short_code":  "TOO-LONG",
						"state":       "archived",
					},
				},
			},
		},
	}
	target := &mockDB{}
	emitter := event.NewMockEmitter()

	svc := NewMigrationService(origin, target, emitter)

	originSchema := &entity.SchemaInfo{
		Tables: []entity.TableInfo{{
			Name:       "orders",
			RowCount:   1,
			PrimaryKey: []string{"id"},
		}},
	}
	mappings := []entity.TableMapping{{
		ID:          "orders",
		OriginTable: "orders",
		TargetTable: "t_orders",
		ColumnMappings: []entity.ColumnMapping{
			{
				OriginColumn: "status_text",
				TargetColumn: "status_flag",
				OriginType:   "varchar(20)",
				TargetType:   "boolean",
				HasMismatch:  true,
				TransformRules: []entity.TransformRule{
					{MatchType: "convert"},
				},
			},
			{OriginColumn: "external_id", TargetColumn: "external_id", OriginType: "varchar(36)", TargetType: "uuid"},
			{OriginColumn: "short_code", TargetColumn: "short_code", OriginType: "varchar(20)", TargetType: "varchar(5)"},
			{OriginColumn: "state", TargetColumn: "state", OriginType: "varchar(20)", TargetType: "enum"},
		},
	}}
	draft := entity.TargetSchemaDraft{
		Enums: []entity.EnumInfo{{
			Name:   "order_state_enum",
			Labels: []string{"draft", "paid"},
		}},
		Tables: []entity.TargetTableDraft{{
			Name: "t_orders",
			Columns: []entity.TargetColumnDraft{
				{Name: "status_flag", DataType: "boolean", IsNullable: true},
				{Name: "external_id", DataType: "uuid", IsNullable: true},
				{Name: "short_code", DataType: "varchar(5)", IsNullable: true},
				{Name: "state", DataType: "enum", EnumType: "order_state_enum", IsNullable: true},
			},
		}},
	}

	result, err := svc.ValidateData(context.Background(), mappings, originSchema, &entity.SchemaInfo{}, draft, entity.ValidationOptions{})
	require.NoError(t, err)
	require.NotNil(t, result)
	require.Len(t, result.Issues, 4)

	byType := make(map[string]entity.ValidationIssue, len(result.Issues))
	for _, issue := range result.Issues {
		byType[issue.IssueType] = issue
		assert.True(t, issue.Blocking)
	}

	logs := emittedLogMessages(emitter)
	assert.Contains(t, logs, "Starting mapped-value validation scans...")
	assert.Contains(t, logs, "Scanning orders -> t_orders for mapped-value validation across 4 column(s)...")
	assert.Contains(t, logs, "Finished mapped-value validation for orders -> t_orders (1 rows checked)")

	assert.Equal(t, int64(1), byType["transform_invalid"].AffectedRows)
	assert.Equal(t, int64(1), byType["invalid_uuid"].AffectedRows)
	assert.Equal(t, int64(1), byType["value_too_long"].AffectedRows)
	assert.Equal(t, int64(1), byType["invalid_enum"].AffectedRows)
	assert.Equal(t, []string{"maybe"}, byType["transform_invalid"].SampleValues)
	assert.Equal(t, "trim | lower", byType["invalid_uuid"].SuggestedTransformExpression)
	assert.NotEmpty(t, byType["invalid_uuid"].SuggestedTransformRules)
	assert.Equal(t, []string{"archived"}, byType["invalid_enum"].SampleValues)
	assert.NotEmpty(t, byType["invalid_enum"].SuggestedTransformRules)
}

func TestMigrationService_ValidateData_FindsMissingReferencedOriginRowsForRealForeignKeys(t *testing.T) {
	origin := &validationMockDB{
		mockDB: mockDB{
			rowsByTable: map[string][]map[string]interface{}{
				"customers": {
					{"id": int64(1)},
				},
				"orders": {
					{"id": int64(10), "customer_id": int64(2)},
				},
			},
		},
	}
	target := &mockDB{}
	emitter := event.NewMockEmitter()

	svc := NewMigrationService(origin, target, emitter)

	originSchema := &entity.SchemaInfo{
		Tables: []entity.TableInfo{
			{
				Name:       "customers",
				RowCount:   1,
				PrimaryKey: []string{"id"},
			},
			{
				Name:       "orders",
				RowCount:   1,
				PrimaryKey: []string{"id"},
				ForeignKeys: []entity.FKInfo{
					{
						ConstraintName:   "orders_customer_id_fkey",
						ColumnName:       "customer_id",
						ReferencedTable:  "customers",
						ReferencedColumn: "id",
					},
				},
			},
		},
	}
	mappings := []entity.TableMapping{
		{
			ID:          "customers",
			OriginTable: "customers",
			TargetTable: "t_customers",
			ColumnMappings: []entity.ColumnMapping{
				{OriginColumn: "id", TargetColumn: "id", OriginType: "int", TargetType: "int"},
			},
		},
		{
			ID:          "orders",
			OriginTable: "orders",
			TargetTable: "t_orders",
			ColumnMappings: []entity.ColumnMapping{
				{OriginColumn: "id", TargetColumn: "id", OriginType: "int", TargetType: "int"},
				{OriginColumn: "customer_id", TargetColumn: "customer_id", OriginType: "int", TargetType: "int"},
			},
		},
	}
	draft := entity.TargetSchemaDraft{
		Tables: []entity.TargetTableDraft{
			{
				Name:       "t_customers",
				PrimaryKey: []string{"id"},
				Columns: []entity.TargetColumnDraft{
					{Name: "id", DataType: "integer", IsPrimaryKey: true},
				},
			},
			{
				Name:       "t_orders",
				PrimaryKey: []string{"id"},
				Columns: []entity.TargetColumnDraft{
					{Name: "id", DataType: "integer", IsPrimaryKey: true},
					{Name: "customer_id", DataType: "integer", IsNullable: true},
				},
			},
		},
	}

	result, err := svc.ValidateData(context.Background(), mappings, originSchema, &entity.SchemaInfo{}, draft, entity.ValidationOptions{})
	require.NoError(t, err)
	require.NotNil(t, result)
	require.Len(t, result.Issues, 1)
	assert.Equal(t, "fk_missing_reference", result.Issues[0].IssueType)
	assert.True(t, result.Issues[0].Blocking)
	assert.Equal(t, int64(1), result.Issues[0].AffectedRows)
	assert.ElementsMatch(t, []string{entity.ValidationResolutionSkipRow, entity.ValidationResolutionNullTuple}, result.Issues[0].AllowedResolutions)
	logs := emittedLogMessages(emitter)
	assert.Contains(t, logs, "Starting real foreign-key validation scans...")
	assert.Contains(t, logs, "Loading referenced origin keys from customers for foreign-key validation...")
	assert.Contains(t, logs, "Scanning orders -> t_orders for real foreign-key validation across 1 foreign key(s)...")
	assert.Contains(t, logs, "Finished real foreign-key validation for orders -> t_orders (1 rows checked)")
}

func TestMigrationService_ValidateData_SkipsDisabledStepsAndEmitsValidationProgress(t *testing.T) {
	origin := &validationMockDB{
		mockDB: mockDB{
			rowsByTable: map[string][]map[string]interface{}{
				"orders": {
					{"id": int64(10), "external_id": "not-a-uuid"},
				},
			},
		},
		rowCounts: map[string]int64{
			"orders": 1,
		},
	}
	target := &mockDB{}
	emitter := event.NewMockEmitter()

	svc := NewMigrationService(origin, target, emitter)

	originSchema := &entity.SchemaInfo{
		Tables: []entity.TableInfo{
			{
				Name:       "orders",
				RowCount:   1,
				PrimaryKey: []string{"id"},
			},
		},
	}
	mappings := []entity.TableMapping{
		{
			ID:          "orders",
			OriginTable: "orders",
			TargetTable: "t_orders",
			ColumnMappings: []entity.ColumnMapping{
				{OriginColumn: "id", TargetColumn: "id", OriginType: "int", TargetType: "int"},
				{OriginColumn: "external_id", TargetColumn: "external_id", OriginType: "varchar(36)", TargetType: "uuid"},
			},
		},
	}
	draft := entity.TargetSchemaDraft{
		Tables: []entity.TargetTableDraft{
			{
				Name:       "t_orders",
				PrimaryKey: []string{"id"},
				Columns: []entity.TargetColumnDraft{
					{Name: "id", DataType: "integer", IsPrimaryKey: true},
					{Name: "external_id", DataType: "uuid", IsNullable: true},
				},
			},
		},
	}

	result, err := svc.ValidateData(
		context.Background(),
		mappings,
		originSchema,
		&entity.SchemaInfo{},
		draft,
		entity.ValidationOptions{DisabledSteps: []string{validationStepMappedValues}},
	)
	require.NoError(t, err)
	require.NotNil(t, result)
	require.Len(t, result.Issues, 0)

	progressEvents := emittedValidationProgress(emitter)
	require.NotEmpty(t, progressEvents)
	finalProgress := progressEvents[len(progressEvents)-1]
	assert.Equal(t, "completed", finalProgress.Status)
	require.Len(t, finalProgress.Steps, 5)
	assert.Equal(t, "completed", finalProgress.Steps[0].Status)
	assert.Equal(t, validationStepMappedValues, finalProgress.Steps[1].StepID)
	assert.Equal(t, "skipped", finalProgress.Steps[1].Status)

	logs := emittedLogs(emitter)
	require.NotEmpty(t, logs)
	var skipLog *entity.LogEntry
	for index := range logs {
		if logs[index].StepID == validationStepMappedValues {
			skipLog = &logs[index]
			break
		}
	}
	require.NotNil(t, skipLog)
	assert.Equal(t, "warn", skipLog.Level)
	assert.Contains(t, skipLog.Message, "Skipped mapped-value validation")
}

func TestMigrationService_ValidateData_SharesRowFetchesAcrossRowValidationStages(t *testing.T) {
	origin := &validationMockDB{
		mockDB: mockDB{
			rowsByTable: map[string][]map[string]interface{}{
				"customers": {
					{"id": int64(1)},
				},
				"orders": {
					{"id": int64(10), "customer_id": int64(999), "external_id": "not-a-uuid"},
				},
			},
		},
		rowCounts: map[string]int64{
			"customers": 1,
			"orders":    1,
		},
	}
	target := &mockDB{}
	emitter := event.NewMockEmitter()

	svc := NewMigrationService(origin, target, emitter)

	originSchema := &entity.SchemaInfo{
		Tables: []entity.TableInfo{
			{
				Name:       "customers",
				RowCount:   1,
				PrimaryKey: []string{"id"},
			},
			{
				Name:       "orders",
				RowCount:   1,
				PrimaryKey: []string{"id"},
				ForeignKeys: []entity.FKInfo{
					{
						ConstraintName:   "orders_customer_id_fkey",
						ColumnName:       "customer_id",
						ReferencedTable:  "customers",
						ReferencedColumn: "id",
					},
				},
			},
		},
	}
	mappings := []entity.TableMapping{
		{
			ID:          "customers",
			OriginTable: "customers",
			TargetTable: "t_customers",
			ColumnMappings: []entity.ColumnMapping{
				{OriginColumn: "id", TargetColumn: "id", OriginType: "int", TargetType: "int"},
			},
		},
		{
			ID:          "orders",
			OriginTable: "orders",
			TargetTable: "t_orders",
			ColumnMappings: []entity.ColumnMapping{
				{OriginColumn: "id", TargetColumn: "id", OriginType: "int", TargetType: "int"},
				{OriginColumn: "customer_id", TargetColumn: "customer_id", OriginType: "int", TargetType: "int"},
				{OriginColumn: "external_id", TargetColumn: "external_id", OriginType: "varchar(36)", TargetType: "uuid"},
			},
		},
	}
	draft := entity.TargetSchemaDraft{
		Tables: []entity.TargetTableDraft{
			{
				Name:       "t_customers",
				PrimaryKey: []string{"id"},
				Columns: []entity.TargetColumnDraft{
					{Name: "id", DataType: "integer", IsPrimaryKey: true},
				},
			},
			{
				Name:       "t_orders",
				PrimaryKey: []string{"id"},
				Columns: []entity.TargetColumnDraft{
					{Name: "id", DataType: "integer", IsPrimaryKey: true},
					{Name: "customer_id", DataType: "integer", IsNullable: true},
					{Name: "external_id", DataType: "uuid", IsNullable: true},
				},
				PseudoForeignKeys: []entity.TargetPseudoFKDraft{
					{
						Name:            "orders_customer_pseudo_fk",
						Columns:         []string{"customer_id"},
						ReferencedTable: "t_customers",
						OnMissingAction: entity.PseudoFKOnMissingSetNull,
					},
				},
			},
		},
	}

	result, err := svc.ValidateData(context.Background(), mappings, originSchema, &entity.SchemaInfo{}, draft, entity.ValidationOptions{})
	require.NoError(t, err)
	require.NotNil(t, result)
	require.Len(t, result.Issues, 3)

	issueTypes := make([]string, 0, len(result.Issues))
	for _, issue := range result.Issues {
		issueTypes = append(issueTypes, issue.IssueType)
	}
	assert.ElementsMatch(t, []string{"invalid_uuid", "fk_missing_reference", "pseudo_fk_missing_reference"}, issueTypes)

	require.Len(t, origin.fetchCalls, 6)
	assert.Equal(t, []string{"customers", "customers", "customers", "customers", "orders", "orders"}, origin.fetchCallTables)
	assert.Equal(t, []string{"id"}, origin.fetchCalls[0].Columns)
	assert.Equal(t, []string{"id", "customer_id", "external_id"}, origin.fetchCalls[4].Columns)
	assert.Equal(t, []string{"id", "customer_id", "external_id"}, origin.fetchCalls[5].Columns)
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
