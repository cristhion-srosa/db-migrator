package entity

const (
	BulkLoadPKGenerationNone            = "none"
	BulkLoadPKGenerationApp             = "app"
	BulkLoadPKGenerationDatabaseDefault = "database_default"
)

type BulkLoadSpec struct {
	TargetTable             string             `json:"targetTable"`
	TargetColumns           []string           `json:"targetColumns"`
	TargetPKColumn          string             `json:"targetPkColumn,omitempty"`
	PKGenerationMode        string             `json:"pkGenerationMode"`
	SkipDuplicates          bool               `json:"skipDuplicates"`
	NeedsNewPK              bool               `json:"needsNewPk"`
	TargetUniqueConstraints []UniqueConstraint `json:"targetUniqueConstraints,omitempty"`
	ReconcileConstraint     *UniqueConstraint  `json:"reconcileConstraint,omitempty"`
	TargetTableInfo         TableInfo          `json:"targetTableInfo"`
}

type StagedRow struct {
	StageID       int64         `json:"stageId"`
	OriginPKToken string        `json:"originPkToken,omitempty"`
	Values        []interface{} `json:"values"`
	CandidatePK   interface{}   `json:"candidatePk,omitempty"`
}

type BulkLoadResult struct {
	IDMappings   []BulkLoadResolvedID `json:"idMappings,omitempty"`
	InsertedRows int64                `json:"insertedRows"`
	SkippedRows  int64                `json:"skippedRows"`
}

type BulkLoadResolvedID struct {
	OriginPKToken string      `json:"originPkToken"`
	TargetPK      interface{} `json:"targetPk"`
}

func FindCoveredUniqueConstraint(columns []string, constraints []UniqueConstraint) (*UniqueConstraint, bool) {
	if len(columns) == 0 || len(constraints) == 0 {
		return nil, false
	}

	columnSet := make(map[string]struct{}, len(columns))
	for _, column := range columns {
		columnSet[column] = struct{}{}
	}

	for i := range constraints {
		if len(constraints[i].Columns) == 0 {
			continue
		}
		covered := true
		for _, column := range constraints[i].Columns {
			if _, ok := columnSet[column]; !ok {
				covered = false
				break
			}
		}
		if covered {
			constraint := constraints[i]
			return &constraint, true
		}
	}

	return nil, false
}
