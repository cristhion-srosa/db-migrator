package application

import (
	"db-migrator/domain/entity"
	"db-migrator/domain/port"
)

const (
	validationStepCompatibility   = "compatibility"
	validationStepMappedValues    = "mapped_values"
	validationStepRealForeignKeys = "real_foreign_keys"
	validationStepUniqueChecks    = "unique_constraints"
	validationStepPseudoForeignKs = "pseudo_foreign_keys"
)

var validationStepOrder = []string{
	validationStepCompatibility,
	validationStepMappedValues,
	validationStepRealForeignKeys,
	validationStepUniqueChecks,
	validationStepPseudoForeignKs,
}

type validationProgressReporter struct {
	emitter          port.EventEmitterPort
	steps            []entity.ValidationStepProgress
	stepIndexByID    map[string]int
	currentStepID    string
	currentStepIndex int
	status           string
}

type validationStepUpdate struct {
	StepID    string
	Status    string
	Processed int64
	Total     int64
	Unit      string
	Detail    string
}

func newValidationProgressReporter(emitter port.EventEmitterPort) *validationProgressReporter {
	steps := make([]entity.ValidationStepProgress, 0, len(validationStepOrder))
	stepIndexByID := make(map[string]int, len(validationStepOrder))
	for index, stepID := range validationStepOrder {
		stepIndexByID[stepID] = index
		steps = append(steps, entity.ValidationStepProgress{
			StepID: stepID,
			Status: "pending",
		})
	}

	reporter := &validationProgressReporter{
		emitter:       emitter,
		steps:         steps,
		stepIndexByID: stepIndexByID,
		status:        "pending",
	}
	reporter.emit()
	return reporter
}

func (r *validationProgressReporter) startStep(stepID string, total int64, unit, detail string) {
	step := r.step(stepID)
	step.Status = "running"
	step.Total = total
	step.Unit = unit
	step.Detail = detail
	if total == 0 {
		step.Processed = 0
	}
	r.currentStepID = stepID
	r.currentStepIndex = r.stepIndexByID[stepID] + 1
	r.status = "running"
	r.emit()
}

func (r *validationProgressReporter) updateStep(stepID string, processed, total int64, unit, detail string) {
	step := r.step(stepID)
	step.Status = "running"
	step.Processed = processed
	step.Total = total
	step.Unit = unit
	step.Detail = detail
	r.currentStepID = stepID
	r.currentStepIndex = r.stepIndexByID[stepID] + 1
	if r.status != "error" {
		r.status = "running"
	}
	r.emit()
}

func (r *validationProgressReporter) syncSteps(currentStepID string, updates []validationStepUpdate) {
	for _, update := range updates {
		step := r.step(update.StepID)
		step.Status = update.Status
		step.Processed = update.Processed
		step.Total = update.Total
		step.Unit = update.Unit
		step.Detail = update.Detail
	}

	r.currentStepID = currentStepID
	if currentStepID == "" {
		r.currentStepIndex = 0
	} else {
		r.currentStepIndex = r.stepIndexByID[currentStepID] + 1
	}
	if r.status != "error" {
		r.status = "running"
	}
	r.emit()
}

func (r *validationProgressReporter) completeStep(stepID, detail string) {
	step := r.step(stepID)
	step.Status = "completed"
	if step.Total > 0 && step.Processed < step.Total {
		step.Processed = step.Total
	}
	if detail != "" {
		step.Detail = detail
	}
	r.currentStepID = stepID
	r.currentStepIndex = r.stepIndexByID[stepID] + 1
	r.status = "running"
	r.emit()
}

func (r *validationProgressReporter) skipStep(stepID, detail string) {
	step := r.step(stepID)
	step.Status = "skipped"
	step.Detail = detail
	step.Processed = 0
	step.Total = 0
	step.Unit = ""
	r.emit()
}

func (r *validationProgressReporter) failStep(stepID, detail string) {
	step := r.step(stepID)
	step.Status = "error"
	step.Detail = detail
	r.currentStepID = stepID
	r.currentStepIndex = r.stepIndexByID[stepID] + 1
	r.status = "error"
	r.emit()
}

func (r *validationProgressReporter) completeRun() {
	r.currentStepID = ""
	r.currentStepIndex = 0
	r.status = "completed"
	r.emit()
}

func (r *validationProgressReporter) step(stepID string) *entity.ValidationStepProgress {
	index, ok := r.stepIndexByID[stepID]
	if !ok {
		return &entity.ValidationStepProgress{}
	}
	return &r.steps[index]
}

func (r *validationProgressReporter) emit() {
	if r == nil || r.emitter == nil {
		return
	}

	steps := make([]entity.ValidationStepProgress, len(r.steps))
	copy(steps, r.steps)
	r.emitter.Emit("validation:progress", entity.ValidationProgress{
		CurrentStepID:    r.currentStepID,
		CurrentStepIndex: r.currentStepIndex,
		TotalSteps:       len(r.steps),
		Status:           r.status,
		Steps:            steps,
	})
}

func disabledValidationSteps(options entity.ValidationOptions) map[string]bool {
	disabled := make(map[string]bool, len(options.DisabledSteps))
	for _, stepID := range options.DisabledSteps {
		disabled[stepID] = true
	}
	return disabled
}
