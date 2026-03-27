package rule

import "strings"

// NormalizeBooleanDefaultLiteral converts common boolean-like literals into a
// SQL-safe canonical boolean literal.
func NormalizeBooleanDefaultLiteral(value string) (string, bool) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return "", false
	}

	unquoted := trimmed
	if len(trimmed) >= 2 {
		if (trimmed[0] == '\'' && trimmed[len(trimmed)-1] == '\'') ||
			(trimmed[0] == '"' && trimmed[len(trimmed)-1] == '"') {
			unquoted = trimmed[1 : len(trimmed)-1]
		}
	}

	switch strings.ToLower(strings.TrimSpace(unquoted)) {
	case "1", "true", "t", "yes", "y", "on":
		return "true", true
	case "0", "false", "f", "no", "n", "off":
		return "false", true
	default:
		return "", false
	}
}
