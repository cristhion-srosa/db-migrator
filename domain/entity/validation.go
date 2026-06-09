package entity

type ValidationIssue struct {
	IssueID                      string          `json:"issueId"`
	OriginTable                  string          `json:"originTable"`
	TargetTable                  string          `json:"targetTable"`
	OriginColumn                 string          `json:"originColumn,omitempty"`
	TargetColumn                 string          `json:"targetColumn,omitempty"`
	OriginColumns                []string        `json:"originColumns,omitempty"`
	TargetColumns                []string        `json:"targetColumns,omitempty"`
	IssueType                    string          `json:"issueType"`
	Message                      string          `json:"message,omitempty"`
	AffectedRows                 int64           `json:"affectedRows"`
	AllowedResolutions           []string        `json:"allowedResolutions,omitempty"`
	Blocking                     bool            `json:"blocking,omitempty"`
	Resolution                   string          `json:"resolution"`
	DefaultValue                 string          `json:"defaultValue"`
	SampleValues                 []string        `json:"sampleValues,omitempty"`
	SuggestedTransformExpression string          `json:"suggestedTransformExpression,omitempty"`
	SuggestedTransformRules      []TransformRule `json:"suggestedTransformRules,omitempty"`
}

type ValidationOptions struct {
	DisabledSteps []string `json:"disabledSteps,omitempty"`
}

type ValidationStepProgress struct {
	StepID    string `json:"stepId"`
	Status    string `json:"status"`
	Processed int64  `json:"processed,omitempty"`
	Total     int64  `json:"total,omitempty"`
	Unit      string `json:"unit,omitempty"`
	Detail    string `json:"detail,omitempty"`
}

type ValidationProgress struct {
	CurrentStepID    string                   `json:"currentStepId,omitempty"`
	CurrentStepIndex int                      `json:"currentStepIndex"`
	TotalSteps       int                      `json:"totalSteps"`
	Status           string                   `json:"status"`
	Steps            []ValidationStepProgress `json:"steps"`
}

type ValidationResult struct {
	Issues []ValidationIssue `json:"issues"`
}
