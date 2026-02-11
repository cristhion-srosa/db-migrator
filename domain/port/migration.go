package port

import (
	"context"

	"go-db-migrator/domain/entity"
)

type IDTrackerPort interface {
	Record(originTable string, originPK interface{}, newPK int64)
	Lookup(originTable string, originPK interface{}) (int64, bool)
	Clear()
}

type MigrationEnginePort interface {
	Execute(ctx context.Context, plan entity.MigrationPlan) error
	Cancel()
}
