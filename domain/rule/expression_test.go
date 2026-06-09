package rule

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestValidateExpression_AcceptsPipeline(t *testing.T) {
	err := ValidateExpression(`trim | lower | replace("sim", "s")`)
	require.NoError(t, err)
}

func TestValidateExpression_RejectsUnknownFunction(t *testing.T) {
	err := ValidateExpression(`wat()`)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unknown expression function")
}

func TestEvaluateExpression_AppliesTextPipeline(t *testing.T) {
	result, err := EvaluateExpression("  SIM  ", `trim | lower | replace("sim", "s")`)
	require.NoError(t, err)
	assert.Equal(t, "s", result)
}

func TestEvaluateExpression_MapSupportsTypedResults(t *testing.T) {
	result, err := EvaluateExpression(" Sim ", `trim | lower | map(null, "s", true, "sim", true, "n", false)`)
	require.NoError(t, err)
	assert.Equal(t, true, result)
}

func TestEvaluateExpression_ParseDate(t *testing.T) {
	result, err := EvaluateExpression("31/03/2026", `trim | parse_date("02/01/2006")`)
	require.NoError(t, err)
	parsed, ok := result.(time.Time)
	require.True(t, ok)
	assert.Equal(t, 2026, parsed.Year())
	assert.Equal(t, time.March, parsed.Month())
	assert.Equal(t, 31, parsed.Day())
}

func TestApplyTransforms_ExpressionThenConvert(t *testing.T) {
	result, err := ApplyTransforms(" Sim ", `trim | lower`, nil, "boolean")
	require.NoError(t, err)
	assert.Equal(t, true, result)
}

func TestApplyTransforms_ExpressionSkipRow(t *testing.T) {
	result, err := ApplyTransforms("anything", `skip_row()`, nil, "text")
	require.NoError(t, err)
	assert.True(t, IsSkipRow(result))
}
