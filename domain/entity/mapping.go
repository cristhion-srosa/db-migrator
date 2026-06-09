package entity

type TableMapping struct {
	ID                  string                `json:"id"`
	OriginTable         string                `json:"originTable"`
	TargetTable         string                `json:"targetTable"`
	ColumnMappings      []ColumnMapping       `json:"columnMappings"`
	SkipNullColumns     []string              `json:"skipNullColumns,omitempty"`
	SkipDuplicateErrors bool                  `json:"skipDuplicateErrors,omitempty"`
	TupleResolutions    []TupleResolutionRule `json:"tupleResolutions,omitempty"`
}

type TupleResolutionRule struct {
	IssueID       string   `json:"issueId"`
	OriginColumns []string `json:"originColumns,omitempty"`
	TargetColumns []string `json:"targetColumns,omitempty"`
	Resolution    string   `json:"resolution"`
}

type ColumnMapping struct {
	OriginColumn        string          `json:"originColumn"`
	TargetColumn        string          `json:"targetColumn"`
	OriginType          string          `json:"originType"`
	TargetType          string          `json:"targetType"`
	HasMismatch         bool            `json:"hasMismatch"`
	TransformsEnabled   bool            `json:"transformsEnabled,omitempty"`
	TransformExpression string          `json:"transformExpression,omitempty"`
	TransformRules      []TransformRule `json:"transformRules,omitempty"`
}

// MatchType can be "convert", "regex", "exact", "prefix", "suffix", "contains", or "default".
type TransformRule struct {
	MatchType   string `json:"matchType"`
	OriginValue string `json:"originValue"`
	TargetValue string `json:"targetValue"`
}
