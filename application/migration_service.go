package application

import (
	"context"

	"go-db-migrator/domain/entity"
	"go-db-migrator/domain/port"
	"go-db-migrator/infrastructure/migration"
)

type MigrationService struct {
	origin  port.DatabasePort
	target  port.DatabasePort
	emitter port.EventEmitterPort
	engine  *migration.Engine
	tracker *migration.IDTracker
}

func NewMigrationService(
	origin port.DatabasePort,
	target port.DatabasePort,
	emitter port.EventEmitterPort,
) *MigrationService {
	tracker := migration.NewIDTracker()
	return &MigrationService{
		origin:  origin,
		target:  target,
		emitter: emitter,
		tracker: tracker,
		engine:  migration.NewEngine(origin, target, tracker, emitter),
	}
}

func (s *MigrationService) BuildPlan(
	mappings []entity.TableMapping,
	originSchema *entity.SchemaInfo,
) entity.MigrationPlan {
	return migration.BuildPlan(mappings, originSchema)
}

func (s *MigrationService) Execute(ctx context.Context, plan entity.MigrationPlan, originSchema, targetSchema *entity.SchemaInfo) error {
	s.tracker.Clear()

	// Provide FK and PK definitions to the engine
	fks := make(map[string][]entity.FKInfo)
	originPKs := make(map[string][]string)
	for _, t := range originSchema.Tables {
		if len(t.ForeignKeys) > 0 {
			fks[t.Name] = t.ForeignKeys
		}
		if len(t.PrimaryKey) > 0 {
			originPKs[t.Name] = t.PrimaryKey
		}
	}
	s.engine.SetOriginFKs(fks)
	s.engine.SetOriginPKs(originPKs)

	targetPKs := make(map[string][]string)
	if targetSchema != nil {
		for _, t := range targetSchema.Tables {
			if len(t.PrimaryKey) > 0 {
				targetPKs[t.Name] = t.PrimaryKey
			}
		}
	}
	s.engine.SetTargetPKs(targetPKs)

	return s.engine.Execute(ctx, plan)
}

func (s *MigrationService) Cancel() {
	if s.engine != nil {
		s.engine.Cancel()
	}
}
