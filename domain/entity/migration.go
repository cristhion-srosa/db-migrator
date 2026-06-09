package entity

import "time"

type MigrationPlan struct {
	Steps    []MigrationStep    `json:"steps"`
	Triggers []TriggerMigration `json:"triggers,omitempty"`
}

type MigrationStep struct {
	Order             int                    `json:"order"`
	TableMapping      TableMapping           `json:"tableMapping"`
	OriginRowCount    int64                  `json:"originRowCount"`
	IsLargest         bool                   `json:"isLargest"`
	PseudoForeignKeys []CompiledPseudoFKPlan `json:"pseudoForeignKeys,omitempty"`
}

type PseudoFKOriginLookup struct {
	OriginTable        string   `json:"originTable"`
	LocalOriginColumns []string `json:"localOriginColumns"`
}

type CompiledPseudoFKPlan struct {
	IssueID                 string                 `json:"issueId"`
	Name                    string                 `json:"name"`
	TargetTable             string                 `json:"targetTable"`
	LocalTargetColumns      []string               `json:"localTargetColumns"`
	LocalOriginColumns      []string               `json:"localOriginColumns"`
	ReferencedTargetTable   string                 `json:"referencedTargetTable"`
	ReferencedTargetPK      []string               `json:"referencedTargetPk"`
	ReferencedOriginTables  []string               `json:"referencedOriginTables,omitempty"`
	ReferencedOriginLookups []PseudoFKOriginLookup `json:"referencedOriginLookups,omitempty"`
	OnMissingAction         string                 `json:"onMissingAction"`
	CreateRealConstraint    bool                   `json:"createRealConstraint,omitempty"`
	PartialNullResolution   string                 `json:"partialNullResolution,omitempty"`
}

func (p CompiledPseudoFKPlan) OriginLookups() []PseudoFKOriginLookup {
	if len(p.ReferencedOriginLookups) > 0 {
		return p.ReferencedOriginLookups
	}
	if len(p.ReferencedOriginTables) == 0 || len(p.LocalOriginColumns) == 0 {
		return nil
	}

	lookups := make([]PseudoFKOriginLookup, 0, len(p.ReferencedOriginTables))
	for _, tableName := range p.ReferencedOriginTables {
		lookups = append(lookups, PseudoFKOriginLookup{
			OriginTable:        tableName,
			LocalOriginColumns: append([]string(nil), p.LocalOriginColumns...),
		})
	}
	return lookups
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
	StepID    string    `json:"stepId,omitempty"`
	Message   string    `json:"message"`
	Data      string    `json:"data,omitempty"`
}
