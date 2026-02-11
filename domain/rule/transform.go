package rule

import (
	"fmt"
	"strings"

	"go-db-migrator/domain/entity"
)

// ValidateRules checks for conflicting transform rules.
// Two rules conflict if they have the same match type and origin value
// but produce different target values, making the outcome ambiguous.
func ValidateRules(rules []entity.TransformRule) []string {
	var errors []string
	seen := make(map[string]string)

	for _, r := range rules {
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
// It tries exact match first, then prefix/suffix/contains, then falls back to default ("*").
func ApplyRules(value interface{}, rules []entity.TransformRule) (interface{}, error) {
	strVal := fmt.Sprintf("%v", value)

	var defaultRule *entity.TransformRule

	for i := range rules {
		r := &rules[i]

		switch r.MatchType {
		case "exact":
			if strVal == r.OriginValue {
				return r.TargetValue, nil
			}
		case "prefix":
			if strings.HasPrefix(strVal, r.OriginValue) {
				return r.TargetValue, nil
			}
		case "suffix":
			if strings.HasSuffix(strVal, r.OriginValue) {
				return r.TargetValue, nil
			}
		case "contains":
			if strings.Contains(strVal, r.OriginValue) {
				return r.TargetValue, nil
			}
		case "default":
			defaultRule = r
		}
	}

	if defaultRule != nil {
		return defaultRule.TargetValue, nil
	}

	return nil, fmt.Errorf("no transform rule matches value '%s'", strVal)
}
