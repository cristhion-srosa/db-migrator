package rule

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"db-migrator/domain/entity"
)

func TestValidateRules_NoConflicts(t *testing.T) {
	rules := []entity.TransformRule{
		{MatchType: "exact", OriginValue: "yes", TargetValue: "true"},
		{MatchType: "exact", OriginValue: "no", TargetValue: "false"},
		{MatchType: "default", OriginValue: "*", TargetValue: "false"},
	}

	errors := ValidateRules(rules)
	assert.Empty(t, errors)
}

func TestValidateRules_DuplicateSameTarget(t *testing.T) {
	rules := []entity.TransformRule{
		{MatchType: "exact", OriginValue: "yes", TargetValue: "true"},
		{MatchType: "exact", OriginValue: "yes", TargetValue: "true"},
	}

	errors := ValidateRules(rules)
	assert.Empty(t, errors)
}

func TestValidateRules_Conflict(t *testing.T) {
	rules := []entity.TransformRule{
		{MatchType: "exact", OriginValue: "yes", TargetValue: "true"},
		{MatchType: "exact", OriginValue: "yes", TargetValue: "false"},
	}

	errors := ValidateRules(rules)
	require.Len(t, errors, 1)
	assert.Contains(t, errors[0], "conflicting rules")
}

func TestValidateRules_DifferentMatchTypes(t *testing.T) {
	rules := []entity.TransformRule{
		{MatchType: "exact", OriginValue: "yes", TargetValue: "true"},
		{MatchType: "prefix", OriginValue: "yes", TargetValue: "false"},
	}

	errors := ValidateRules(rules)
	assert.Empty(t, errors)
}

func TestValidateRules_InvalidRegex(t *testing.T) {
	rules := []entity.TransformRule{
		{MatchType: "regex", OriginValue: "(", TargetValue: "true"},
	}

	errors := ValidateRules(rules)
	require.Len(t, errors, 1)
	assert.Contains(t, errors[0], "invalid regex")
}

func TestApplyRules_ExactMatch(t *testing.T) {
	rules := []entity.TransformRule{
		{MatchType: "exact", OriginValue: "yes", TargetValue: "true"},
		{MatchType: "exact", OriginValue: "no", TargetValue: "false"},
	}

	result, err := ApplyRules("yes", rules, "")
	require.NoError(t, err)
	assert.Equal(t, "true", result)

	result, err = ApplyRules("no", rules, "")
	require.NoError(t, err)
	assert.Equal(t, "false", result)
}

func TestApplyRules_PrefixMatch(t *testing.T) {
	rules := []entity.TransformRule{
		{MatchType: "prefix", OriginValue: "active", TargetValue: "1"},
	}

	result, err := ApplyRules("active_user", rules, "")
	require.NoError(t, err)
	assert.Equal(t, "1", result)
}

func TestApplyRules_SuffixMatch(t *testing.T) {
	rules := []entity.TransformRule{
		{MatchType: "suffix", OriginValue: "_deleted", TargetValue: "0"},
	}

	result, err := ApplyRules("user_deleted", rules, "")
	require.NoError(t, err)
	assert.Equal(t, "0", result)
}

func TestApplyRules_ContainsMatch(t *testing.T) {
	rules := []entity.TransformRule{
		{MatchType: "contains", OriginValue: "admin", TargetValue: "1"},
	}

	result, err := ApplyRules("super_admin_user", rules, "")
	require.NoError(t, err)
	assert.Equal(t, "1", result)
}

func TestApplyRules_RegexMatch(t *testing.T) {
	rules := []entity.TransformRule{
		{MatchType: "regex", OriginValue: `(?i)^(s|sim|yes)$`, TargetValue: "true"},
	}

	result, err := ApplyRules("Sim", rules, "boolean")
	require.NoError(t, err)
	assert.Equal(t, true, result)
}

func TestApplyRules_DefaultFallback(t *testing.T) {
	rules := []entity.TransformRule{
		{MatchType: "exact", OriginValue: "yes", TargetValue: "true"},
		{MatchType: "default", OriginValue: "*", TargetValue: "false"},
	}

	result, err := ApplyRules("anything_else", rules, "")
	require.NoError(t, err)
	assert.Equal(t, "false", result)
}

func TestApplyRules_KeepOriginalValue(t *testing.T) {
	rules := []entity.TransformRule{
		{MatchType: "regex", OriginValue: `^[0-9a-f-]+$`, TargetValue: TransformTargetValueKeep},
	}

	result, err := ApplyRules("abc-123", rules, "uuid")
	require.NoError(t, err)
	assert.Equal(t, "abc-123", result)
}

func TestApplyRules_SkipRowTargetValue(t *testing.T) {
	rules := []entity.TransformRule{
		{MatchType: "default", OriginValue: "*", TargetValue: TransformTargetValueSkipRow},
	}

	result, err := ApplyRules("anything", rules, "text")
	require.NoError(t, err)
	assert.True(t, IsSkipRow(result))
}

func TestApplyRules_NoMatch(t *testing.T) {
	rules := []entity.TransformRule{
		{MatchType: "exact", OriginValue: "yes", TargetValue: "true"},
	}

	_, err := ApplyRules("no", rules, "")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "no transform rule matches")
}

func TestApplyRules_ExactTakesPrecedence(t *testing.T) {
	rules := []entity.TransformRule{
		{MatchType: "exact", OriginValue: "yes", TargetValue: "exact_match"},
		{MatchType: "prefix", OriginValue: "y", TargetValue: "prefix_match"},
		{MatchType: "default", OriginValue: "*", TargetValue: "default"},
	}

	result, err := ApplyRules("yes", rules, "")
	require.NoError(t, err)
	assert.Equal(t, "exact_match", result)
}

func TestApplyRules_NumericValue(t *testing.T) {
	rules := []entity.TransformRule{
		{MatchType: "exact", OriginValue: "42", TargetValue: "true"},
		{MatchType: "default", OriginValue: "*", TargetValue: "false"},
	}

	result, err := ApplyRules(42, rules, "")
	require.NoError(t, err)
	assert.Equal(t, "true", result)
}

func TestApplyRules_ConvertMatchType(t *testing.T) {
	rules := []entity.TransformRule{
		{MatchType: "convert"},
	}

	result, err := ApplyRules("S", rules, "boolean")
	require.NoError(t, err)
	assert.Equal(t, true, result)

	result, err = ApplyRules("123", rules, "integer")
	require.NoError(t, err)
	assert.Equal(t, int64(123), result)
}

func TestApplyRules_ConvertFallsThrough(t *testing.T) {
	rules := []entity.TransformRule{
		{MatchType: "convert"},
		{MatchType: "default", OriginValue: "*", TargetValue: "0"},
	}

	// "abc" can't be converted to int, should fall through to default
	result, err := ApplyRules("abc", rules, "integer")
	require.NoError(t, err)
	assert.Equal(t, int64(0), result)
}

func TestApplyRules_CoercesExactMatchToBool(t *testing.T) {
	rules := []entity.TransformRule{
		{MatchType: "exact", OriginValue: "S", TargetValue: "true"},
		{MatchType: "exact", OriginValue: "N", TargetValue: "false"},
	}

	result, err := ApplyRules("S", rules, "boolean")
	require.NoError(t, err)
	assert.Equal(t, true, result)

	result, err = ApplyRules("N", rules, "boolean")
	require.NoError(t, err)
	assert.Equal(t, false, result)
}

func TestApplyRules_CoercesDefaultToInt(t *testing.T) {
	rules := []entity.TransformRule{
		{MatchType: "default", OriginValue: "*", TargetValue: "0"},
	}

	result, err := ApplyRules("anything", rules, "bigint")
	require.NoError(t, err)
	assert.Equal(t, int64(0), result)
}

func TestApplyRules_NoTargetTypeReturnsString(t *testing.T) {
	rules := []entity.TransformRule{
		{MatchType: "exact", OriginValue: "yes", TargetValue: "true"},
	}

	result, err := ApplyRules("yes", rules, "")
	require.NoError(t, err)
	assert.Equal(t, "true", result)
}
