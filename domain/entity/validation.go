package entity

type ValidationIssue struct {
	OriginTable  string `json:"originTable"`
	TargetTable  string `json:"targetTable"`
	OriginColumn string `json:"originColumn"`
	TargetColumn string `json:"targetColumn"`
	IssueType    string `json:"issueType"`
	AffectedRows int64  `json:"affectedRows"`
	Resolution   string `json:"resolution"`
	DefaultValue string `json:"defaultValue"`
}

type ValidationResult struct {
	Issues []ValidationIssue `json:"issues"`
}
