package entity

const (
	TriggerProofPassed  = "passed"
	TriggerProofFailed  = "failed"
	TriggerProofSkipped = "skipped"
)

type TriggerMigration struct {
	ID             string   `json:"id"`
	Name           string   `json:"name"`
	OriginTable    string   `json:"originTable"`
	TargetTable    string   `json:"targetTable,omitempty"`
	Timing         string   `json:"timing"`
	Events         []string `json:"events"`
	Level          string   `json:"level"`
	EnabledMode    string   `json:"enabledMode,omitempty"`
	SourceSQL      string   `json:"sourceSQL"`
	SQL            string   `json:"sql"`
	Keep           bool     `json:"keep"`
	FunctionSchema string   `json:"functionSchema,omitempty"`
	FunctionName   string   `json:"functionName,omitempty"`
	Definer        string   `json:"definer,omitempty"`
	ActionOrder    *int     `json:"actionOrder,omitempty"`
}

type TriggerReviewIssue struct {
	Code     string `json:"code"`
	Severity string `json:"severity"`
	Message  string `json:"message"`
}

type TriggerReview struct {
	TriggerID    string               `json:"triggerId"`
	Name         string               `json:"name"`
	OriginTable  string               `json:"originTable"`
	TargetTable  string               `json:"targetTable,omitempty"`
	Keep         bool                 `json:"keep"`
	Compatible   bool                 `json:"compatible"`
	Blocking     bool                 `json:"blocking"`
	ProofStatus  string               `json:"proofStatus"`
	ProofMessage string               `json:"proofMessage,omitempty"`
	Issues       []TriggerReviewIssue `json:"issues,omitempty"`
}

type TriggerReviewResult struct {
	Reviews []TriggerReview `json:"reviews"`
}
