package rule

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type expressionStage struct {
	name string
	args []interface{}
}

func ValidateExpression(expression string) error {
	if strings.TrimSpace(expression) == "" {
		return nil
	}
	stages, err := parseExpression(expression)
	if err != nil {
		return err
	}
	for _, stage := range stages {
		if !isKnownExpressionFunction(stage.name) {
			return fmt.Errorf("unknown expression function %q", stage.name)
		}
		if _, err := applyExpressionStage(nil, stage); err != nil {
			if strings.Contains(err.Error(), "does not match any provided layout") {
				continue
			}
			return err
		}
	}
	return nil
}

func EvaluateExpression(value interface{}, expression string) (interface{}, error) {
	if strings.TrimSpace(expression) == "" {
		return value, nil
	}

	stages, err := parseExpression(expression)
	if err != nil {
		return nil, err
	}

	current := value
	for _, stage := range stages {
		current, err = applyExpressionStage(current, stage)
		if err != nil {
			return nil, err
		}
		if IsSkipRow(current) {
			return current, nil
		}
	}

	return current, nil
}

func parseExpression(expression string) ([]expressionStage, error) {
	parts, err := splitTopLevel(expression, '|')
	if err != nil {
		return nil, err
	}
	stages := make([]expressionStage, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		stage, err := parseExpressionStage(part)
		if err != nil {
			return nil, err
		}
		stages = append(stages, stage)
	}
	if len(stages) == 0 {
		return nil, fmt.Errorf("expression is empty")
	}
	return stages, nil
}

func parseExpressionStage(part string) (expressionStage, error) {
	name := strings.TrimSpace(part)
	argsText := ""
	if idx := strings.Index(part, "("); idx >= 0 {
		if !strings.HasSuffix(strings.TrimSpace(part), ")") {
			return expressionStage{}, fmt.Errorf("invalid expression stage %q", part)
		}
		name = strings.TrimSpace(part[:idx])
		argsText = strings.TrimSpace(part[idx+1 : len(strings.TrimSpace(part))-1])
	}
	if name == "" {
		return expressionStage{}, fmt.Errorf("expression stage has no name")
	}
	args, err := parseExpressionArgs(argsText)
	if err != nil {
		return expressionStage{}, fmt.Errorf("%s: %w", name, err)
	}
	return expressionStage{name: strings.ToLower(name), args: args}, nil
}

func parseExpressionArgs(argsText string) ([]interface{}, error) {
	if strings.TrimSpace(argsText) == "" {
		return nil, nil
	}
	parts, err := splitTopLevel(argsText, ',')
	if err != nil {
		return nil, err
	}
	args := make([]interface{}, 0, len(parts))
	for _, part := range parts {
		arg, err := parseExpressionLiteral(strings.TrimSpace(part))
		if err != nil {
			return nil, err
		}
		args = append(args, arg)
	}
	return args, nil
}

func parseExpressionLiteral(part string) (interface{}, error) {
	if part == "" {
		return "", nil
	}
	if strings.HasPrefix(part, `"`) || strings.HasPrefix(part, `'`) {
		if len(part) < 2 {
			return nil, fmt.Errorf("invalid string literal %q", part)
		}
		if strings.HasPrefix(part, `'`) {
			part = `"` + strings.ReplaceAll(part[1:len(part)-1], `"`, `\"`) + `"`
		}
		value, err := strconv.Unquote(part)
		if err != nil {
			return nil, fmt.Errorf("invalid string literal %q: %w", part, err)
		}
		return value, nil
	}

	switch strings.ToLower(part) {
	case "null":
		return nil, nil
	case "true":
		return true, nil
	case "false":
		return false, nil
	}

	if integer, err := strconv.ParseInt(part, 10, 64); err == nil {
		return integer, nil
	}
	if floating, err := strconv.ParseFloat(part, 64); err == nil {
		return floating, nil
	}

	return part, nil
}

func splitTopLevel(input string, separator rune) ([]string, error) {
	var (
		parts         []string
		current       strings.Builder
		depth         int
		inSingleQuote bool
		inDoubleQuote bool
		escaped       bool
	)

	for _, r := range input {
		switch {
		case escaped:
			current.WriteRune(r)
			escaped = false
		case r == '\\':
			current.WriteRune(r)
			escaped = true
		case r == '\'' && !inDoubleQuote:
			inSingleQuote = !inSingleQuote
			current.WriteRune(r)
		case r == '"' && !inSingleQuote:
			inDoubleQuote = !inDoubleQuote
			current.WriteRune(r)
		case !inSingleQuote && !inDoubleQuote && r == '(':
			depth++
			current.WriteRune(r)
		case !inSingleQuote && !inDoubleQuote && r == ')':
			depth--
			if depth < 0 {
				return nil, fmt.Errorf("unbalanced parentheses in %q", input)
			}
			current.WriteRune(r)
		case !inSingleQuote && !inDoubleQuote && depth == 0 && r == separator:
			parts = append(parts, current.String())
			current.Reset()
		default:
			current.WriteRune(r)
		}
	}

	if depth != 0 || inSingleQuote || inDoubleQuote {
		return nil, fmt.Errorf("unterminated expression %q", input)
	}

	parts = append(parts, current.String())
	return parts, nil
}

func applyExpressionStage(current interface{}, stage expressionStage) (interface{}, error) {
	switch stage.name {
	case "value":
		if err := requireArgCount(stage, 0); err != nil {
			return nil, err
		}
		return current, nil
	case "trim":
		if err := requireArgCount(stage, 0); err != nil {
			return nil, err
		}
		text, ok := expressionTextValue(current)
		if !ok {
			return current, nil
		}
		return strings.TrimSpace(text), nil
	case "lower":
		if err := requireArgCount(stage, 0); err != nil {
			return nil, err
		}
		text, ok := expressionTextValue(current)
		if !ok {
			return current, nil
		}
		return strings.ToLower(text), nil
	case "upper":
		if err := requireArgCount(stage, 0); err != nil {
			return nil, err
		}
		text, ok := expressionTextValue(current)
		if !ok {
			return current, nil
		}
		return strings.ToUpper(text), nil
	case "replace":
		if err := requireArgCount(stage, 2); err != nil {
			return nil, err
		}
		text, ok := expressionTextValue(current)
		if !ok {
			return current, nil
		}
		return strings.ReplaceAll(text, fmt.Sprint(stage.args[0]), fmt.Sprint(stage.args[1])), nil
	case "regex_replace":
		if err := requireArgCount(stage, 2); err != nil {
			return nil, err
		}
		text, ok := expressionTextValue(current)
		if !ok {
			return current, nil
		}
		matcher, err := regexp.Compile(fmt.Sprint(stage.args[0]))
		if err != nil {
			return nil, fmt.Errorf("regex_replace: invalid regex %q: %w", stage.args[0], err)
		}
		return matcher.ReplaceAllString(text, fmt.Sprint(stage.args[1])), nil
	case "empty_to_null":
		if err := requireArgCount(stage, 0); err != nil {
			return nil, err
		}
		text, ok := expressionTextValue(current)
		if !ok {
			return current, nil
		}
		if strings.TrimSpace(text) == "" {
			return nil, nil
		}
		return current, nil
	case "null_if":
		if err := requireArgCount(stage, 1); err != nil {
			return nil, err
		}
		if expressionValuesEqual(current, stage.args[0]) {
			return nil, nil
		}
		return current, nil
	case "set":
		if err := requireArgCount(stage, 1); err != nil {
			return nil, err
		}
		return stage.args[0], nil
	case "map":
		if len(stage.args) == 0 || len(stage.args)%2 == 0 {
			return nil, fmt.Errorf("map: expected default value followed by key/value pairs")
		}
		for index := 1; index < len(stage.args); index += 2 {
			if expressionValuesEqual(current, stage.args[index]) {
				return stage.args[index+1], nil
			}
		}
		return stage.args[0], nil
	case "parse_date":
		if len(stage.args) == 0 {
			return nil, fmt.Errorf("parse_date: expected at least one layout")
		}
		text, ok := expressionTextValue(current)
		if !ok {
			return current, nil
		}
		text = strings.TrimSpace(text)
		if text == "" {
			return nil, nil
		}
		for _, arg := range stage.args {
			layout := fmt.Sprint(arg)
			if parsed, err := time.Parse(layout, text); err == nil {
				return parsed, nil
			}
		}
		return nil, fmt.Errorf("parse_date: %q does not match any provided layout", text)
	case "skip_row":
		if err := requireArgCount(stage, 0); err != nil {
			return nil, err
		}
		return skipRowSentinel{}, nil
	default:
		return nil, fmt.Errorf("unknown expression function %q", stage.name)
	}
}

func isKnownExpressionFunction(name string) bool {
	switch name {
	case "value", "trim", "lower", "upper", "replace", "regex_replace", "empty_to_null", "null_if", "set", "map", "parse_date", "skip_row":
		return true
	default:
		return false
	}
}

func requireArgCount(stage expressionStage, expected int) error {
	if len(stage.args) != expected {
		return fmt.Errorf("%s: expected %d argument(s), got %d", stage.name, expected, len(stage.args))
	}
	return nil
}

func expressionTextValue(current interface{}) (string, bool) {
	switch value := current.(type) {
	case nil:
		return "", false
	case string:
		return value, true
	case []byte:
		return string(value), true
	default:
		return fmt.Sprint(current), true
	}
}

func expressionValuesEqual(left interface{}, right interface{}) bool {
	switch {
	case left == nil && right == nil:
		return true
	case left == nil || right == nil:
		return false
	default:
		return fmt.Sprint(left) == fmt.Sprint(right)
	}
}
