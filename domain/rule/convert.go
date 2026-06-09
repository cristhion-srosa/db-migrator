package rule

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Maps common truthy/falsy strings to bool, including Brazilian Portuguese
var boolMappings = map[string]bool{
	"s": true, "n": false,
	"y":   true,
	"sim": true, "nao": false, "não": false,
	"yes": true, "no": false,
	"true": true, "false": false,
	"verdadeiro": true, "falso": false,
	"t": true, "f": false,
	"v": true,
	"1": true, "0": false,
}

var dateFormats = []string{
	"2006-01-02",
	"2006-01-02 15:04:05",
	"2006-01-02T15:04:05Z07:00", // RFC3339
	"02/01/2006",                // DD/MM/YYYY (BR)
	"01/02/2006",                // MM/DD/YYYY (US)
	"02/01/2006 15:04:05",
	"01/02/2006 15:04:05",
}

// ConvertValue attempts automatic type conversion from any value to the
// target category (bool, int, float, date, time, string, text).
func ConvertValue(value interface{}, targetCategory string) (interface{}, error) {
	if value == nil {
		return nil, nil
	}

	switch targetCategory {
	case "bool":
		return convertToBool(value)
	case "int":
		return convertToInt64(value)
	case "float":
		return convertToFloat64(value)
	case "date":
		return convertToTime(value)
	case "string", "text":
		return fmt.Sprintf("%v", value), nil
	default:
		return value, nil
	}
}

func convertToBool(value interface{}) (bool, error) {
	switch v := value.(type) {
	case bool:
		return v, nil
	case int64:
		return v != 0, nil
	case int:
		return v != 0, nil
	case int32:
		return v != 0, nil
	case float64:
		return v != 0, nil
	case []byte:
		return convertBoolFromString(string(v))
	}

	str := strings.TrimSpace(strings.ToLower(fmt.Sprintf("%v", value)))
	return convertBoolFromString(str)
}

func convertBoolFromString(s string) (bool, error) {
	s = strings.TrimSpace(strings.ToLower(s))
	if b, ok := boolMappings[s]; ok {
		return b, nil
	}
	return false, fmt.Errorf("cannot convert %q to bool", s)
}

func LookupBoolMapping(s string) (bool, bool) {
	s = strings.TrimSpace(strings.ToLower(s))
	b, ok := boolMappings[s]
	return b, ok
}

func convertToInt64(value interface{}) (int64, error) {
	switch v := value.(type) {
	case int64:
		return v, nil
	case int:
		return int64(v), nil
	case int32:
		return int64(v), nil
	case float64:
		return int64(v), nil
	case float32:
		return int64(v), nil
	case bool:
		if v {
			return 1, nil
		}
		return 0, nil
	case []byte:
		return parseInt64FromString(string(v))
	}

	return parseInt64FromString(fmt.Sprintf("%v", value))
}

func parseInt64FromString(s string) (int64, error) {
	s = strings.TrimSpace(s)

	if n, err := strconv.ParseInt(s, 10, 64); err == nil {
		return n, nil
	}

	// Try float then truncate
	if f, err := strconv.ParseFloat(s, 64); err == nil {
		return int64(f), nil
	}

	// Try bool mappings (S→1, N→0)
	if b, ok := boolMappings[strings.ToLower(s)]; ok {
		if b {
			return 1, nil
		}
		return 0, nil
	}

	return 0, fmt.Errorf("cannot convert %q to int64", s)
}

func convertToFloat64(value interface{}) (float64, error) {
	switch v := value.(type) {
	case float64:
		return v, nil
	case float32:
		return float64(v), nil
	case int64:
		return float64(v), nil
	case int:
		return float64(v), nil
	case int32:
		return float64(v), nil
	case bool:
		if v {
			return 1, nil
		}
		return 0, nil
	case []byte:
		return parseFloat64FromString(string(v))
	}

	return parseFloat64FromString(fmt.Sprintf("%v", value))
}

func parseFloat64FromString(s string) (float64, error) {
	s = strings.TrimSpace(s)

	if f, err := strconv.ParseFloat(s, 64); err == nil {
		return f, nil
	}

	// Handle comma as decimal separator (e.g. "1.234,56" → "1234.56")
	if strings.Contains(s, ",") {
		normalized := strings.ReplaceAll(s, ".", "")
		normalized = strings.Replace(normalized, ",", ".", 1)
		if f, err := strconv.ParseFloat(normalized, 64); err == nil {
			return f, nil
		}
	}

	return 0, fmt.Errorf("cannot convert %q to float64", s)
}

func convertToTime(value interface{}) (interface{}, error) {
	switch v := value.(type) {
	case time.Time:
		return v, nil
	case []byte:
		return parseTimeFromString(string(v))
	}

	str := fmt.Sprintf("%v", value)
	return parseTimeFromString(str)
}

func parseTimeFromString(s string) (interface{}, error) {
	s = strings.TrimSpace(s)

	// MySQL zero date → nil
	if s == "0000-00-00" || s == "0000-00-00 00:00:00" {
		return nil, nil
	}

	for _, layout := range dateFormats {
		if t, err := time.Parse(layout, s); err == nil {
			return t, nil
		}
	}

	return nil, fmt.Errorf("cannot convert %q to time", s)
}
