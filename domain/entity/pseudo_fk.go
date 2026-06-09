package entity

const (
	PseudoFKOnMissingKeepOld = "keep_old"
	PseudoFKOnMissingSetNull = "set_null"

	ValidationResolutionSkip      = "skip"
	ValidationResolutionDefault   = "default"
	ValidationResolutionNull      = "null"
	ValidationResolutionIgnore    = "ignore"
	ValidationResolutionSkipRow   = "skip_row"
	ValidationResolutionNullTuple = "null_tuple"
)

type TargetPseudoFKDraft struct {
	Name                 string   `json:"name"`
	Columns              []string `json:"columns"`
	ReferencedTable      string   `json:"referencedTable"`
	OnMissingAction      string   `json:"onMissingAction"`
	CreateRealConstraint bool     `json:"createRealConstraint,omitempty"`
}

func (f TargetPseudoFKDraft) LocalColumns() []string {
	if len(f.Columns) == 0 {
		return nil
	}
	return append([]string(nil), f.Columns...)
}
