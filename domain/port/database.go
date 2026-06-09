package port

import (
	"context"

	"db-migrator/domain/entity"
)

type FetchRowsRequest struct {
	Columns []string
	OrderBy []string
	Limit   int
	Offset  int
	After   []interface{}
}

type BulkLoadSession interface {
	StageRows(ctx context.Context, rows []entity.StagedRow) error
	Commit(ctx context.Context) (entity.BulkLoadResult, error)
	Abort(ctx context.Context) error
}

type DatabasePort interface {
	Driver() string
	Connect(ctx context.Context, cfg entity.ConnectionConfig) error
	Close() error
	IntrospectSchema(ctx context.Context) (*entity.SchemaInfo, error)
	FetchRows(ctx context.Context, table string, req FetchRowsRequest) ([]map[string]interface{}, error)
	BeginBulkLoad(ctx context.Context, spec entity.BulkLoadSpec) (BulkLoadSession, error)
	InsertRow(ctx context.Context, table string, values map[string]interface{}, pkColumn string) (interface{}, error)
	InsertBatch(ctx context.Context, table string, columns []string, rows [][]interface{}, pkColumn string, skipDuplicates bool) ([]interface{}, error)
	GetRowCount(ctx context.Context, table string) (int64, error)
	CountWhere(ctx context.Context, table, condition string) (int64, error)
	CountDuplicatesAcrossTables(ctx context.Context, table1 string, cols1 []string, table2 string, cols2 []string) (int64, error)
	DisableFKChecks(ctx context.Context) error
	EnableFKChecks(ctx context.Context) error
	BeginTx(ctx context.Context) error
	CommitTx(ctx context.Context) error
	RollbackTx(ctx context.Context) error
	RenderSchemaPlan(live *entity.SchemaInfo, draft entity.TargetSchemaDraft, plan entity.SchemaChangePlan) (entity.SchemaChangePlan, error)
	ApplySchemaPlan(ctx context.Context, plan entity.SchemaChangePlan) error
	RollbackSchemaPlan(ctx context.Context, plan entity.SchemaChangePlan) error
}
