package application

import (
	"context"
	"fmt"

	"db-migrator/domain/entity"
	"db-migrator/domain/port"
	"db-migrator/infrastructure/database"
)

type ConnectionService struct {
	originDB     port.DatabasePort
	targetDB     port.DatabasePort
	originSchema *entity.SchemaInfo
	targetSchema *entity.SchemaInfo
}

func NewConnectionService() *ConnectionService {
	return &ConnectionService{}
}

func (s *ConnectionService) ConnectOrigin(ctx context.Context, cfg entity.ConnectionConfig) error {
	adapter, err := database.NewDatabaseAdapter(cfg.Driver)
	if err != nil {
		return err
	}
	if err := adapter.Connect(ctx, cfg); err != nil {
		return fmt.Errorf("origin connection failed: %w", err)
	}
	s.originDB = adapter
	s.originSchema = nil
	return nil
}

func (s *ConnectionService) ConnectTarget(ctx context.Context, cfg entity.ConnectionConfig) error {
	adapter, err := database.NewDatabaseAdapter(cfg.Driver)
	if err != nil {
		return err
	}
	if err := adapter.Connect(ctx, cfg); err != nil {
		return fmt.Errorf("target connection failed: %w", err)
	}
	s.targetDB = adapter
	s.targetSchema = nil
	return nil
}

func (s *ConnectionService) GetOriginSchema(ctx context.Context) (*entity.SchemaInfo, error) {
	if s.originDB == nil {
		return nil, fmt.Errorf("origin database not connected")
	}
	if s.originSchema != nil {
		return s.originSchema, nil
	}
	schema, err := s.originDB.IntrospectSchema(ctx)
	if err != nil {
		return nil, err
	}
	s.originSchema = schema
	return schema, nil
}

func (s *ConnectionService) GetTargetSchema(ctx context.Context) (*entity.SchemaInfo, error) {
	if s.targetDB == nil {
		return nil, fmt.Errorf("target database not connected")
	}
	if s.targetSchema != nil {
		return s.targetSchema, nil
	}
	schema, err := s.targetDB.IntrospectSchema(ctx)
	if err != nil {
		return nil, err
	}
	s.targetSchema = schema
	return schema, nil
}

func (s *ConnectionService) DisconnectAll() {
	if s.originDB != nil {
		s.originDB.Close()
		s.originDB = nil
	}
	if s.targetDB != nil {
		s.targetDB.Close()
		s.targetDB = nil
	}
	s.originSchema = nil
	s.targetSchema = nil
}

func (s *ConnectionService) RefreshTargetSchema(ctx context.Context) (*entity.SchemaInfo, error) {
	if s.targetDB == nil {
		return nil, fmt.Errorf("target database not connected")
	}
	schema, err := s.targetDB.IntrospectSchema(ctx)
	if err != nil {
		return nil, err
	}
	s.targetSchema = schema
	return schema, nil
}

func (s *ConnectionService) OriginDB() port.DatabasePort            { return s.originDB }
func (s *ConnectionService) TargetDB() port.DatabasePort            { return s.targetDB }
func (s *ConnectionService) CachedOriginSchema() *entity.SchemaInfo { return s.originSchema }
func (s *ConnectionService) CachedTargetSchema() *entity.SchemaInfo { return s.targetSchema }
