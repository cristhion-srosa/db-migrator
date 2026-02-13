package main

import (
	"context"

	"db-migrator/application"
	"db-migrator/domain/entity"
	"db-migrator/infrastructure/event"
)

type MigratorService struct {
	ctx          context.Context
	connSvc      *application.ConnectionService
	mappingSvc   *application.MappingService
	migrationSvc *application.MigrationService
}

func NewMigratorService() *MigratorService {
	return &MigratorService{
		connSvc:    application.NewConnectionService(),
		mappingSvc: application.NewMappingService(),
	}
}

func (s *MigratorService) Startup(ctx context.Context) {
	s.ctx = ctx
}

func (s *MigratorService) Shutdown(ctx context.Context) {
	s.connSvc.DisconnectAll()
}

// Connection methods

func (s *MigratorService) ConnectOrigin(cfg entity.ConnectionConfig) error {
	return s.connSvc.ConnectOrigin(s.ctx, cfg)
}

func (s *MigratorService) ConnectTarget(cfg entity.ConnectionConfig) error {
	return s.connSvc.ConnectTarget(s.ctx, cfg)
}

func (s *MigratorService) DisconnectAll() {
	s.connSvc.DisconnectAll()
	s.migrationSvc = nil
}

// Schema methods

func (s *MigratorService) GetOriginSchema() (*entity.SchemaInfo, error) {
	return s.connSvc.GetOriginSchema(s.ctx)
}

func (s *MigratorService) GetTargetSchema() (*entity.SchemaInfo, error) {
	return s.connSvc.GetTargetSchema(s.ctx)
}

// Mapping methods

func (s *MigratorService) ValidateTableMappings(mappings []entity.TableMapping) ([]string, error) {
	originSchema, err := s.connSvc.GetOriginSchema(s.ctx)
	if err != nil {
		return nil, err
	}
	targetSchema, err := s.connSvc.GetTargetSchema(s.ctx)
	if err != nil {
		return nil, err
	}
	return s.mappingSvc.ValidateTableMappings(mappings, originSchema, targetSchema), nil
}

func (s *MigratorService) DetectTypeMismatches(mapping entity.TableMapping) []entity.ColumnMapping {
	return s.mappingSvc.DetectTypeMismatches(mapping)
}

func (s *MigratorService) AutoMapColumns(originTableName string, targetTableName string) ([]entity.ColumnMapping, error) {
	originSchema, err := s.connSvc.GetOriginSchema(s.ctx)
	if err != nil {
		return nil, err
	}
	targetSchema, err := s.connSvc.GetTargetSchema(s.ctx)
	if err != nil {
		return nil, err
	}

	var originTable, targetTable entity.TableInfo
	for _, t := range originSchema.Tables {
		if t.Name == originTableName {
			originTable = t
			break
		}
	}
	for _, t := range targetSchema.Tables {
		if t.Name == targetTableName {
			targetTable = t
			break
		}
	}

	return s.mappingSvc.AutoMapColumns(originTable, targetTable), nil
}

func (s *MigratorService) SuggestTransformRules(originType, targetType string) []entity.TransformRule {
	return s.mappingSvc.SuggestTransformRules(originType, targetType)
}

func (s *MigratorService) AutoMapTables() ([]entity.TableMapping, error) {
	originSchema, err := s.connSvc.GetOriginSchema(s.ctx)
	if err != nil {
		return nil, err
	}
	targetSchema, err := s.connSvc.GetTargetSchema(s.ctx)
	if err != nil {
		return nil, err
	}
	return s.mappingSvc.AutoMapTables(originSchema, targetSchema), nil
}

// Migration methods

func (s *MigratorService) BuildMigrationPlan(mappings []entity.TableMapping) (*entity.MigrationPlan, error) {
	originSchema, err := s.connSvc.GetOriginSchema(s.ctx)
	if err != nil {
		return nil, err
	}

	s.migrationSvc = application.NewMigrationService(
		s.connSvc.OriginDB(),
		s.connSvc.TargetDB(),
		event.NewWailsEmitter(s.ctx),
	)

	plan := s.migrationSvc.BuildPlan(mappings, originSchema)
	return &plan, nil
}

func (s *MigratorService) ExecuteMigration(plan entity.MigrationPlan, config entity.MigrationConfig) error {
	if s.migrationSvc == nil {
		return errNoMigrationService()
	}
	originSchema := s.connSvc.CachedOriginSchema()
	if originSchema == nil {
		return errNoSchema()
	}
	targetSchema := s.connSvc.CachedTargetSchema()
	return s.migrationSvc.Execute(s.ctx, plan, originSchema, targetSchema, config)
}

func (s *MigratorService) CancelMigration() {
	if s.migrationSvc != nil {
		s.migrationSvc.Cancel()
	}
}

func (s *MigratorService) ValidateData(mappings []entity.TableMapping) (*entity.ValidationResult, error) {
	s.ensureMigrationService()
	originSchema := s.connSvc.CachedOriginSchema()
	if originSchema == nil {
		return nil, errNoSchema()
	}
	targetSchema := s.connSvc.CachedTargetSchema()
	return s.migrationSvc.ValidateData(s.ctx, mappings, originSchema, targetSchema)
}

func (s *MigratorService) ApplyValidationResolutions(
	mappings []entity.TableMapping,
	issues []entity.ValidationIssue,
) []entity.TableMapping {
	return application.ApplyValidationResolutions(mappings, issues)
}

func (s *MigratorService) ensureMigrationService() {
	if s.migrationSvc == nil {
		s.migrationSvc = application.NewMigrationService(
			s.connSvc.OriginDB(),
			s.connSvc.TargetDB(),
			event.NewWailsEmitter(s.ctx),
		)
	}
}

func errNoMigrationService() error {
	return &serviceError{"migration plan must be built before execution"}
}

func errNoSchema() error {
	return &serviceError{"origin schema not available"}
}

type serviceError struct {
	msg string
}

func (e *serviceError) Error() string { return e.msg }
