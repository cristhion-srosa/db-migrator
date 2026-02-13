package port

import (
	"context"

	"db-migrator/domain/entity"
)

type DatabasePort interface {
	Connect(ctx context.Context, cfg entity.ConnectionConfig) error
	Close() error
	IntrospectSchema(ctx context.Context) (*entity.SchemaInfo, error)
	FetchRows(ctx context.Context, table string, columns []string, orderByPK []string, offset, limit int) ([]map[string]interface{}, error)
	InsertRow(ctx context.Context, table string, values map[string]interface{}, pkColumn string) (int64, error)
	InsertBatch(ctx context.Context, table string, columns []string, rows [][]interface{}, pkColumn string, skipDuplicates bool) ([]int64, error)
	GetRowCount(ctx context.Context, table string) (int64, error)
	CountWhere(ctx context.Context, table, condition string) (int64, error)
	CountDuplicatesAcrossTables(ctx context.Context, table1 string, cols1 []string, table2 string, cols2 []string) (int64, error)
	DisableFKChecks(ctx context.Context) error
	EnableFKChecks(ctx context.Context) error
	BeginTx(ctx context.Context) error
	CommitTx(ctx context.Context) error
	RollbackTx(ctx context.Context) error
}
