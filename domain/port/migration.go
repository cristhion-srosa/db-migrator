package port

import (
	"context"

	"db-migrator/domain/entity"
)

type IDTrackerPort interface {
	Record(originTable string, originPK interface{}, newPK interface{})
	RecordToken(originTable string, originPKToken string, newPK interface{})
	Lookup(originTable string, originPK interface{}) (interface{}, bool)
	Clear()
}

type MigrationEnginePort interface {
	Execute(ctx context.Context, plan entity.MigrationPlan) error
	Cancel()
}
