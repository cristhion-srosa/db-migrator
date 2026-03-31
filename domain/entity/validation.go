package entity

type ValidationIssue struct {
	IssueID            string   `json:"issueId"`
	OriginTable        string   `json:"originTable"`
	TargetTable        string   `json:"targetTable"`
	OriginColumn       string   `json:"originColumn,omitempty"`
	TargetColumn       string   `json:"targetColumn,omitempty"`
	OriginColumns      []string `json:"originColumns,omitempty"`
	TargetColumns      []string `json:"targetColumns,omitempty"`
	IssueType          string   `json:"issueType"`
	Message            string   `json:"message,omitempty"`
	AffectedRows       int64    `json:"affectedRows"`
	AllowedResolutions []string `json:"allowedResolutions,omitempty"`
	Resolution         string   `json:"resolution"`
	DefaultValue       string   `json:"defaultValue"`
}

type ValidationResult struct {
	Issues []ValidationIssue `json:"issues"`
}
