package rule

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestConvertValue_NilPassthrough(t *testing.T) {
	result, err := ConvertValue(nil, "int")
	require.NoError(t, err)
	assert.Nil(t, result)
}

func TestConvertValue_ToBool(t *testing.T) {
	tests := []struct {
		input    interface{}
		expected bool
	}{
		{"S", true}, {"N", false},
		{"s", true}, {"n", false},
		{"Y", true},
		{"sim", true}, {"nao", false}, {"não", false},
		{"yes", true}, {"no", false},
		{"true", true}, {"false", false},
		{"verdadeiro", true}, {"falso", false},
		{"1", true}, {"0", false},
		{"T", true}, {"F", false},
		{"V", true},
		{int64(1), true}, {int64(0), false},
		{true, true}, {false, false},
		{float64(3.14), true}, {float64(0), false},
		{[]byte("S"), true}, {[]byte("N"), false},
	}

	for _, tt := range tests {
		result, err := ConvertValue(tt.input, "bool")
		require.NoError(t, err, "input: %v", tt.input)
		assert.Equal(t, tt.expected, result, "input: %v", tt.input)
	}
}

func TestConvertValue_ToBool_InvalidInput(t *testing.T) {
	_, err := ConvertValue("maybe", "bool")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "cannot convert")
}

func TestConvertValue_ToInt64(t *testing.T) {
	tests := []struct {
		input    interface{}
		expected int64
	}{
		{"123", int64(123)},
		{"-42", int64(-42)},
		{"3.7", int64(3)},  // float truncated
		{int64(99), int64(99)},
		{int(5), int64(5)},
		{float64(2.9), int64(2)},
		{true, int64(1)},
		{false, int64(0)},
		{"S", int64(1)},   // bool mapping fallback
		{"N", int64(0)},
		{[]byte("42"), int64(42)},
	}

	for _, tt := range tests {
		result, err := ConvertValue(tt.input, "int")
		require.NoError(t, err, "input: %v", tt.input)
		assert.Equal(t, tt.expected, result, "input: %v", tt.input)
	}
}

func TestConvertValue_ToInt64_InvalidInput(t *testing.T) {
	_, err := ConvertValue("abc", "int")
	assert.Error(t, err)
}

func TestConvertValue_ToFloat64(t *testing.T) {
	tests := []struct {
		input    interface{}
		expected float64
	}{
		{"3.14", 3.14},
		{int64(10), float64(10)},
		{float64(2.5), 2.5},
		{true, float64(1)},
		{false, float64(0)},
		{"1.234,56", 1234.56},  // Brazilian format
		{[]byte("9.5"), 9.5},
	}

	for _, tt := range tests {
		result, err := ConvertValue(tt.input, "float")
		require.NoError(t, err, "input: %v", tt.input)
		assert.InDelta(t, tt.expected, result, 0.001, "input: %v", tt.input)
	}
}

func TestConvertValue_ToFloat64_InvalidInput(t *testing.T) {
	_, err := ConvertValue("abc", "float")
	assert.Error(t, err)
}

func TestConvertValue_ToTime(t *testing.T) {
	result, err := ConvertValue("2024-01-15", "date")
	require.NoError(t, err)
	tm, ok := result.(time.Time)
	require.True(t, ok)
	assert.Equal(t, 2024, tm.Year())
	assert.Equal(t, time.January, tm.Month())
	assert.Equal(t, 15, tm.Day())
}

func TestConvertValue_ToTime_WithTime(t *testing.T) {
	result, err := ConvertValue("2024-01-15 10:30:00", "date")
	require.NoError(t, err)
	tm := result.(time.Time)
	assert.Equal(t, 10, tm.Hour())
	assert.Equal(t, 30, tm.Minute())
}

func TestConvertValue_ToTime_BrazilianFormat(t *testing.T) {
	result, err := ConvertValue("15/01/2024", "date")
	require.NoError(t, err)
	tm := result.(time.Time)
	assert.Equal(t, 2024, tm.Year())
	assert.Equal(t, time.January, tm.Month())
	assert.Equal(t, 15, tm.Day())
}

func TestConvertValue_ToTime_MySQLZeroDate(t *testing.T) {
	result, err := ConvertValue("0000-00-00", "date")
	require.NoError(t, err)
	assert.Nil(t, result)

	result, err = ConvertValue("0000-00-00 00:00:00", "date")
	require.NoError(t, err)
	assert.Nil(t, result)
}

func TestConvertValue_ToTime_PassthroughTimeValue(t *testing.T) {
	now := time.Now()
	result, err := ConvertValue(now, "date")
	require.NoError(t, err)
	assert.Equal(t, now, result)
}

func TestConvertValue_ToTime_ByteSlice(t *testing.T) {
	result, err := ConvertValue([]byte("2024-06-15"), "date")
	require.NoError(t, err)
	tm := result.(time.Time)
	assert.Equal(t, 2024, tm.Year())
}

func TestConvertValue_ToTime_InvalidInput(t *testing.T) {
	_, err := ConvertValue("not-a-date", "date")
	assert.Error(t, err)
}

func TestConvertValue_ToString(t *testing.T) {
	result, err := ConvertValue(42, "string")
	require.NoError(t, err)
	assert.Equal(t, "42", result)

	result, err = ConvertValue(true, "text")
	require.NoError(t, err)
	assert.Equal(t, "true", result)
}

func TestConvertValue_UnknownCategory(t *testing.T) {
	result, err := ConvertValue("hello", "unknown")
	require.NoError(t, err)
	assert.Equal(t, "hello", result)
}
