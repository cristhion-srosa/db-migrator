package entity

import "time"

type MigrationPlan struct {
	Steps []MigrationStep `json:"steps"`
}

type MigrationStep struct {
	Order          int          `json:"order"`
	TableMapping   TableMapping `json:"tableMapping"`
	OriginRowCount int64        `json:"originRowCount"`
	IsLargest      bool         `json:"isLargest"`
}

type MigrationProgress struct {
	CurrentTable  string `json:"currentTable"`
	CurrentStep   int    `json:"currentStep"`
	TotalSteps    int    `json:"totalSteps"`
	RowsProcessed int64  `json:"rowsProcessed"`
	TotalRows     int64  `json:"totalRows"`
	Status        string `json:"status"` // "running", "completed", "error"
}

type LogEntry struct {
	Timestamp time.Time `json:"timestamp"`
	Level     string    `json:"level"` // "info", "warn", "error"
	Table     string    `json:"table"`
	Row       int64     `json:"row,omitempty"`
	Message   string    `json:"message"`
	Data      string    `json:"data,omitempty"`
}
