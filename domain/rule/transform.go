package rule

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"db-migrator/domain/entity"
)

const (
	TransformTargetValueNull    = "NULL"
	TransformTargetValueKeep    = "KEEP"
	TransformTargetValueSkipRow = "SKIP_ROW"
)

type skipRowSentinel struct{}

func IsSkipRow(value interface{}) bool {
	_, ok := value.(skipRowSentinel)
	return ok
}

func ApplyTransforms(value interface{}, expression string, rules []entity.TransformRule, targetType string) (interface{}, error) {
	current := value

	if strings.TrimSpace(expression) != "" {
		var err error
		current, err = EvaluateExpression(current, expression)
		if err != nil {
			return nil, err
		}
		if IsSkipRow(current) {
			return current, nil
		}
	}

	if len(rules) > 0 {
		return ApplyRules(current, rules, targetType)
	}

	if strings.TrimSpace(expression) == "" {
		return current, nil
	}

	return ConvertValue(current, NormalizeType(targetType))
}

// ValidateRules checks for conflicting transform rules.
// Two rules conflict if they have the same match type and origin value
// but produce different target values, making the outcome ambiguous.
func ValidateRules(rules []entity.TransformRule) []string {
	var errors []string
	seen := make(map[string]string)

	for _, r := range rules {
		if r.MatchType == "regex" {
			if _, err := regexp.Compile(r.OriginValue); err != nil {
				errors = append(errors, fmt.Sprintf("invalid regex %q: %v", r.OriginValue, err))
			}
		}
		key := r.MatchType + ":" + r.OriginValue
		if existing, ok := seen[key]; ok {
			if existing != r.TargetValue {
				errors = append(errors, fmt.Sprintf(
					"conflicting rules: %s match on '%s' maps to both '%s' and '%s'",
					r.MatchType, r.OriginValue, existing, r.TargetValue,
				))
			}
		} else {
			seen[key] = r.TargetValue
		}
	}

	return errors
}

// ApplyRules transforms a value using the rule set.
// It tries convert first, then exact match, then prefix/suffix/contains,
// then falls back to default ("*"). The targetType (raw DB type like
// "boolean", "bigint") is used to coerce matched string values into the
// correct Go type for the target column.
func ApplyRules(value interface{}, rules []entity.TransformRule, targetType string) (interface{}, error) {
	targetCat := NormalizeType(targetType)

	// Handle nil input: look for rules that match NULL origin values
	if value == nil {
		for i := range rules {
			r := &rules[i]
			if r.OriginValue == TransformTargetValueNull {
				return applyRuleTarget(r.TargetValue, value, targetCat)
			}
		}
		// Check for default rule as fallback
		for i := range rules {
			r := &rules[i]
			if r.MatchType == "default" {
				return applyRuleTarget(r.TargetValue, value, targetCat)
			}
		}
		return nil, nil
	}

	strVal := fmt.Sprintf("%v", value)

	var defaultRule *entity.TransformRule

	for i := range rules {
		r := &rules[i]

		switch r.MatchType {
		case "convert":
			converted, err := ConvertValue(value, targetCat)
			if err == nil {
				return converted, nil
			}
			// Fall through to next rule on failure
		case "exact":
			if strVal == r.OriginValue {
				return applyRuleTarget(r.TargetValue, value, targetCat)
			}
		case "prefix":
			if strings.HasPrefix(strVal, r.OriginValue) {
				return applyRuleTarget(r.TargetValue, value, targetCat)
			}
		case "suffix":
			if strings.HasSuffix(strVal, r.OriginValue) {
				return applyRuleTarget(r.TargetValue, value, targetCat)
			}
		case "contains":
			if strings.Contains(strVal, r.OriginValue) {
				return applyRuleTarget(r.TargetValue, value, targetCat)
			}
		case "regex":
			matcher, err := regexp.Compile(r.OriginValue)
			if err != nil {
				return nil, fmt.Errorf("invalid regex %q: %w", r.OriginValue, err)
			}
			if matcher.MatchString(strVal) {
				return applyRuleTarget(r.TargetValue, value, targetCat)
			}
		case "default":
			defaultRule = r
		}
	}

	if defaultRule != nil {
		return applyRuleTarget(defaultRule.TargetValue, value, targetCat)
	}

	return nil, fmt.Errorf("no transform rule matches value '%s'", strVal)
}

func applyRuleTarget(targetValue string, original interface{}, targetCat string) (interface{}, error) {
	switch strings.ToUpper(strings.TrimSpace(targetValue)) {
	case TransformTargetValueNull:
		return nil, nil
	case TransformTargetValueKeep:
		return original, nil
	case TransformTargetValueSkipRow:
		return skipRowSentinel{}, nil
	default:
		return coerceToTargetType(targetValue, targetCat)
	}
}

// coerceToTargetType converts a string value from a matched rule into the
// Go type expected by the target column, so database/sql doesn't fail on
// type assertion (e.g. "true" → bool, "123" → int64).
func coerceToTargetType(val string, targetCat string) (interface{}, error) {
	if strings.EqualFold(strings.TrimSpace(val), TransformTargetValueNull) {
		return nil, nil
	}
	switch targetCat {
	case "bool":
		return strconv.ParseBool(val)
	case "int":
		return strconv.ParseInt(val, 10, 64)
	case "float":
		return strconv.ParseFloat(val, 64)
	default:
		return val, nil
	}
}
