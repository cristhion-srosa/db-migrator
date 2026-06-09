package application

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"db-migrator/domain/entity"
	"db-migrator/domain/port"
)

type connectionServiceDBStub struct {
	introspectCalls int
	schema          *entity.SchemaInfo
	err             error
}

func (s *connectionServiceDBStub) Driver() string { return "postgres" }
func (s *connectionServiceDBStub) Connect(ctx context.Context, cfg entity.ConnectionConfig) error {
	return nil
}
func (s *connectionServiceDBStub) Close() error { return nil }
func (s *connectionServiceDBStub) IntrospectSchema(ctx context.Context) (*entity.SchemaInfo, error) {
	s.introspectCalls++
	if s.err != nil {
		return nil, s.err
	}
	return s.schema, nil
}
func (s *connectionServiceDBStub) FetchRows(ctx context.Context, table string, req port.FetchRowsRequest) ([]map[string]interface{}, error) {
	return nil, nil
}
func (s *connectionServiceDBStub) BeginBulkLoad(ctx context.Context, spec entity.BulkLoadSpec) (port.BulkLoadSession, error) {
	return &connectionServiceBulkStub{}, nil
}
func (s *connectionServiceDBStub) InsertRow(ctx context.Context, table string, values map[string]interface{}, pkColumn string) (interface{}, error) {
	return nil, nil
}
func (s *connectionServiceDBStub) InsertBatch(ctx context.Context, table string, columns []string, rows [][]interface{}, pkColumn string, skipDuplicates bool) ([]interface{}, error) {
	return nil, nil
}
func (s *connectionServiceDBStub) GetRowCount(ctx context.Context, table string) (int64, error) {
	return 0, nil
}
func (s *connectionServiceDBStub) CountWhere(ctx context.Context, table, condition string) (int64, error) {
	return 0, nil
}
func (s *connectionServiceDBStub) CountDuplicatesAcrossTables(ctx context.Context, table1 string, cols1 []string, table2 string, cols2 []string) (int64, error) {
	return 0, nil
}
func (s *connectionServiceDBStub) DisableFKChecks(ctx context.Context) error { return nil }
func (s *connectionServiceDBStub) EnableFKChecks(ctx context.Context) error  { return nil }
func (s *connectionServiceDBStub) BeginTx(ctx context.Context) error         { return nil }
func (s *connectionServiceDBStub) CommitTx(ctx context.Context) error        { return nil }
func (s *connectionServiceDBStub) RollbackTx(ctx context.Context) error      { return nil }
func (s *connectionServiceDBStub) RenderSchemaPlan(live *entity.SchemaInfo, draft entity.TargetSchemaDraft, plan entity.SchemaChangePlan) (entity.SchemaChangePlan, error) {
	return plan, nil
}
func (s *connectionServiceDBStub) ApplySchemaPlan(ctx context.Context, plan entity.SchemaChangePlan) error {
	return nil
}
func (s *connectionServiceDBStub) RollbackSchemaPlan(ctx context.Context, plan entity.SchemaChangePlan) error {
	return nil
}

type connectionServiceBulkStub struct{}

func (s *connectionServiceBulkStub) StageRows(ctx context.Context, rows []entity.StagedRow) error {
	return nil
}

func (s *connectionServiceBulkStub) Commit(ctx context.Context) (entity.BulkLoadResult, error) {
	return entity.BulkLoadResult{}, nil
}

func (s *connectionServiceBulkStub) Abort(ctx context.Context) error {
	return nil
}

func TestConnectionServiceGetOriginSchemaCachesTriggerInventory(t *testing.T) {
	actionOrder := 1
	originSchema := &entity.SchemaInfo{
		Triggers: []entity.TriggerInfo{{
			Name:          "users_before_insert",
			Table:         "users",
			Timing:        "BEFORE",
			Events:        []string{"INSERT"},
			Level:         "ROW",
			EnabledMode:   "ORIGIN",
			DefinitionSQL: "CREATE TRIGGER users_before_insert BEFORE INSERT ON users FOR EACH ROW EXECUTE FUNCTION public.audit_users()",
			ActionOrder:   &actionOrder,
		}},
	}
	originDB := &connectionServiceDBStub{schema: originSchema}
	svc := NewConnectionService()
	svc.originDB = originDB

	first, err := svc.GetOriginSchema(context.Background())
	require.NoError(t, err)
	second, err := svc.GetOriginSchema(context.Background())
	require.NoError(t, err)

	assert.Same(t, originSchema, first)
	assert.Same(t, first, second)
	assert.Same(t, first, svc.CachedOriginSchema())
	assert.Equal(t, []entity.TriggerInfo{{
		Name:          "users_before_insert",
		Table:         "users",
		Timing:        "BEFORE",
		Events:        []string{"INSERT"},
		Level:         "ROW",
		EnabledMode:   "ORIGIN",
		DefinitionSQL: "CREATE TRIGGER users_before_insert BEFORE INSERT ON users FOR EACH ROW EXECUTE FUNCTION public.audit_users()",
		ActionOrder:   &actionOrder,
	}}, first.Triggers)
	assert.Equal(t, 1, originDB.introspectCalls)
}
