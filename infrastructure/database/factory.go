package database

import (
	"fmt"

	"go-db-migrator/domain/port"
)

func NewDatabaseAdapter(driverType string) (port.DatabasePort, error) {
	switch driverType {
	case "mysql":
		return &MySQLAdapter{}, nil
	case "postgres":
		return &PostgresAdapter{}, nil
	default:
		return nil, fmt.Errorf("unsupported driver: %s", driverType)
	}
}
