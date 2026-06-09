package main

import (
	"context"
	"os"
	"runtime"

	"db-migrator/application"
	"db-migrator/domain/entity"
	"db-migrator/infrastructure/event"
	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

type MigratorService struct {
	ctx          context.Context
	connSvc      *application.ConnectionService
	mappingSvc   *application.MappingService
	schemaSvc    *application.SchemaService
	migrationSvc *application.MigrationService
}

func NewMigratorService() *MigratorService {
	return &MigratorService{
		connSvc:    application.NewConnectionService(),
		mappingSvc: application.NewMappingService(),
		schemaSvc:  application.NewSchemaService(),
	}
}

func (s *MigratorService) Startup(ctx context.Context) {
	s.ctx = ctx
}

func (s *MigratorService) Shutdown(ctx context.Context) {
	s.connSvc.DisconnectAll()
}

// File helpers

func (s *MigratorService) OpenPlanFileDialog() (string, error) {
	return wailsruntime.OpenFileDialog(s.ctx, wailsruntime.OpenDialogOptions{
		Title:   "Open migration plan",
		Filters: planDialogFilters(),
	})
}

func (s *MigratorService) SavePlanFileDialog(defaultFilename string) (string, error) {
	return wailsruntime.SaveFileDialog(s.ctx, wailsruntime.SaveDialogOptions{
		Title:                "Export migration plan",
		DefaultFilename:      defaultFilename,
		CanCreateDirectories: true,
		Filters:              planDialogFilters(),
	})
}

func planDialogFilters() []wailsruntime.FileFilter {
	if runtime.GOOS == "darwin" {
		// Wails maps macOS filters through UTType filename extensions. A double
		// extension like "dbmplan.json" yields nil and crashes Cocoa. We keep the
		// app-level filename/parse validation and skip native filters on Darwin.
		return nil
	}

	return []wailsruntime.FileFilter{
		{
			DisplayName: "DB Migrator plan",
			Pattern:     "*.dbmplan.json",
		},
	}
}

func (s *MigratorService) ReadTextFile(path string) (string, error) {
	bytes, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return string(bytes), nil
}

func (s *MigratorService) WriteTextFile(path, contents string) error {
	return os.WriteFile(path, []byte(contents), 0o644)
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

func (s *MigratorService) GetTargetSchemaDraft() (*entity.TargetSchemaDraft, error) {
	targetSchema, err := s.connSvc.GetTargetSchema(s.ctx)
	if err != nil {
		return nil, err
	}
	return s.schemaSvc.BuildTargetSchemaDraft(targetSchema), nil
}

func (s *MigratorService) GetTargetColumnTypeOptions() ([]entity.ColumnTypeOption, error) {
	target := s.connSvc.TargetDB()
	if target == nil {
		return nil, &serviceError{msg: "target database not connected"}
	}
	return s.schemaSvc.TargetColumnTypeOptions(target.Driver()), nil
}

func (s *MigratorService) CloneOriginTableDraft(originTableName string, draft entity.TargetSchemaDraft) (*entity.CloneOriginTableDraftResult, error) {
	originSchema, err := s.connSvc.GetOriginSchema(s.ctx)
	if err != nil {
		return nil, err
	}
	return s.schemaSvc.CreateTargetTableFromOrigin(originSchema, draft, originTableName, s.connSvc.OriginDB().Driver(), s.connSvc.TargetDB().Driver())
}

func (s *MigratorService) CloneOriginColumnDraft(originTableName, originColumnName string) (*entity.TargetColumnDraft, error) {
	originSchema, err := s.connSvc.GetOriginSchema(s.ctx)
	if err != nil {
		return nil, err
	}

	originTable, ok := application.FindTable(originSchema, originTableName)
	if !ok {
		return nil, &serviceError{msg: "origin table not found"}
	}
	for _, col := range originTable.Columns {
		if col.Name == originColumnName {
			draft := s.schemaSvc.CloneOriginColumn(col, s.connSvc.OriginDB().Driver(), s.connSvc.TargetDB().Driver())
			return &draft, nil
		}
	}

	return nil, &serviceError{msg: "origin column not found"}
}

// Mapping methods

func (s *MigratorService) ValidateTableMappings(mappings []entity.TableMapping, draft entity.TargetSchemaDraft) ([]string, error) {
	originSchema, err := s.connSvc.GetOriginSchema(s.ctx)
	if err != nil {
		return nil, err
	}
	return s.mappingSvc.ValidateTableMappings(mappings, originSchema, draft), nil
}

func (s *MigratorService) DetectTypeMismatches(mapping entity.TableMapping) []entity.ColumnMapping {
	return s.mappingSvc.DetectTypeMismatches(mapping)
}

func (s *MigratorService) AutoMapColumns(originTableName string, targetTableName string, draft entity.TargetSchemaDraft) ([]entity.ColumnMapping, error) {
	originSchema, err := s.connSvc.GetOriginSchema(s.ctx)
	if err != nil {
		return nil, err
	}

	originTable, _ := application.FindTable(originSchema, originTableName)
	for _, targetTable := range draft.Tables {
		if targetTable.Name == targetTableName {
			return s.mappingSvc.AutoMapColumnsFromDraft(originTable, targetTable), nil
		}
	}

	targetSchema := s.schemaSvc.DraftToSchemaInfo(draft)
	targetTable, _ := application.FindTable(targetSchema, targetTableName)
	return s.mappingSvc.AutoMapColumns(originTable, targetTable), nil
}

func (s *MigratorService) SuggestTransformRules(originType, targetType string) []entity.TransformRule {
	return s.mappingSvc.SuggestTransformRules(originType, targetType)
}

func (s *MigratorService) AutoMapTables(draft entity.TargetSchemaDraft) ([]entity.TableMapping, error) {
	originSchema, err := s.connSvc.GetOriginSchema(s.ctx)
	if err != nil {
		return nil, err
	}
	return s.mappingSvc.AutoMapTablesFromDraft(originSchema, draft), nil
}

func (s *MigratorService) AutoCreateMissingSameNameTables(
	draft entity.TargetSchemaDraft,
	existingMappings []entity.TableMapping,
) (*entity.AutoCreateSameNameTablesResult, error) {
	originSchema, err := s.connSvc.GetOriginSchema(s.ctx)
	if err != nil {
		return nil, err
	}
	result := s.schemaSvc.AutoCreateSameNameTables(
		originSchema,
		draft,
		existingMappings,
		s.connSvc.OriginDB().Driver(),
		s.connSvc.TargetDB().Driver(),
	)
	return &result, nil
}

func (s *MigratorService) PreviewSchemaChanges(draft entity.TargetSchemaDraft) (*entity.SchemaChangePlan, error) {
	targetSchema, err := s.connSvc.GetTargetSchema(s.ctx)
	if err != nil {
		return nil, err
	}

	plan, err := s.schemaSvc.BuildChangePlan(s.ctx, targetSchema, draft, s.connSvc.TargetDB())
	if err != nil {
		return nil, err
	}
	return plan, nil
}

// Migration methods

func (s *MigratorService) BuildMigrationPlan(
	mappings []entity.TableMapping,
	draft entity.TargetSchemaDraft,
	triggers []entity.TriggerMigration,
) (*entity.MigrationPlan, error) {
	originSchema, err := s.connSvc.GetOriginSchema(s.ctx)
	if err != nil {
		return nil, err
	}
	targetSchema, err := s.connSvc.GetTargetSchema(s.ctx)
	if err != nil {
		return nil, err
	}

	s.migrationSvc = application.NewMigrationService(
		s.connSvc.OriginDB(),
		s.connSvc.TargetDB(),
		event.NewWailsEmitter(s.ctx),
	)

	plan, err := s.migrationSvc.BuildPlan(s.ctx, mappings, originSchema, targetSchema, draft, triggers)
	if err != nil {
		return nil, err
	}
	return &plan, nil
}

func (s *MigratorService) ExecuteMigration(plan entity.MigrationPlan, schemaPlan entity.SchemaChangePlan, config entity.MigrationConfig) error {
	if s.migrationSvc == nil {
		return errNoMigrationService()
	}
	originSchema := s.connSvc.CachedOriginSchema()
	if originSchema == nil {
		return errNoSchema()
	}
	targetSchema := s.connSvc.CachedTargetSchema()
	if err := s.migrationSvc.Execute(s.ctx, plan, schemaPlan, originSchema, targetSchema, config); err != nil {
		return err
	}
	if len(schemaPlan.ForwardSQL) > 0 {
		_, _ = s.connSvc.RefreshTargetSchema(s.ctx)
	}
	return nil
}

func (s *MigratorService) CancelMigration() {
	if s.migrationSvc != nil {
		s.migrationSvc.Cancel()
	}
}

func (s *MigratorService) ValidateData(
	mappings []entity.TableMapping,
	draft entity.TargetSchemaDraft,
	options entity.ValidationOptions,
) (*entity.ValidationResult, error) {
	s.ensureMigrationService()
	originSchema := s.connSvc.CachedOriginSchema()
	if originSchema == nil {
		return nil, errNoSchema()
	}
	targetSchema := s.connSvc.CachedTargetSchema()
	if targetSchema == nil {
		var err error
		targetSchema, err = s.connSvc.GetTargetSchema(s.ctx)
		if err != nil {
			return nil, err
		}
	}
	return s.migrationSvc.ValidateData(s.ctx, mappings, originSchema, targetSchema, draft, options)
}

func (s *MigratorService) ReviewTriggers(
	triggers []entity.TriggerMigration,
	mappings []entity.TableMapping,
	draft entity.TargetSchemaDraft,
) (*entity.TriggerReviewResult, error) {
	originSchema, err := s.connSvc.GetOriginSchema(s.ctx)
	if err != nil {
		return nil, err
	}
	targetSchema, err := s.connSvc.GetTargetSchema(s.ctx)
	if err != nil {
		return nil, err
	}

	service := application.NewMigrationService(
		s.connSvc.OriginDB(),
		s.connSvc.TargetDB(),
		event.NewWailsEmitter(s.ctx),
	)
	result, err := service.ReviewTriggers(s.ctx, triggers, mappings, originSchema, targetSchema, draft)
	if err != nil {
		return nil, err
	}
	return &result, nil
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
