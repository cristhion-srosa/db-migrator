package database

import (
	"fmt"
	"strings"

	"db-migrator/domain/entity"
)

func parseMySQLEnumLabels(columnType string) ([]string, bool) {
	lower := strings.ToLower(strings.TrimSpace(columnType))
	if !strings.HasPrefix(lower, "enum(") {
		return nil, false
	}

	raw := strings.TrimSpace(columnType)
	openIndex := strings.Index(raw, "(")
	closeIndex := strings.LastIndex(raw, ")")
	if openIndex == -1 || closeIndex <= openIndex {
		return nil, false
	}

	body := raw[openIndex+1 : closeIndex]
	if body == "" {
		return []string{}, true
	}

	var labels []string
	var current strings.Builder
	inString := false
	escaped := false
	for i := 0; i < len(body); i++ {
		ch := body[i]
		switch {
		case escaped:
			current.WriteByte(ch)
			escaped = false
		case ch == '\\':
			escaped = true
		case ch == '\'':
			if inString {
				labels = append(labels, current.String())
				current.Reset()
			}
			inString = !inString
		case inString:
			current.WriteByte(ch)
		}
	}

	return labels, true
}

func renderEnumLiteral(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "''") + "'"
}

func renderMySQLEnumType(labels []string) string {
	rendered := make([]string, 0, len(labels))
	for _, label := range labels {
		rendered = append(rendered, renderEnumLiteral(label))
	}
	return fmt.Sprintf("enum(%s)", strings.Join(rendered, ", "))
}

func generatedEnumName(table, column string) string {
	return clampDatabaseIdentifier(fmt.Sprintf("%s_%s_enum", sanitizeDatabaseIdentifier(table), sanitizeDatabaseIdentifier(column)))
}

func sanitizeDatabaseIdentifier(value string) string {
	lower := strings.ToLower(strings.TrimSpace(value))
	var b strings.Builder
	for i := 0; i < len(lower); i++ {
		ch := lower[i]
		if (ch >= 'a' && ch <= 'z') || (ch >= '0' && ch <= '9') {
			b.WriteByte(ch)
			continue
		}
		b.WriteByte('_')
	}
	return strings.Trim(b.String(), "_")
}

func clampDatabaseIdentifier(value string) string {
	if len(value) <= 60 {
		return value
	}
	return value[:60]
}

func normalizeMySQLColumn(tableName string, column entity.ColumnInfo) (entity.ColumnInfo, *entity.EnumInfo) {
	labels, ok := parseMySQLEnumLabels(column.DataType)
	if !ok {
		return column, nil
	}

	enumName := generatedEnumName(tableName, column.Name)
	column.DataType = "enum"
	column.EnumType = enumName
	return column, &entity.EnumInfo{
		Name:   enumName,
		Labels: append([]string(nil), labels...),
	}
}

func normalizePostgresColumn(column entity.ColumnInfo, udtName string, enums map[string]entity.EnumInfo) entity.ColumnInfo {
	if _, ok := enums[udtName]; ok {
		column.DataType = "enum"
		column.EnumType = udtName
		return column
	}
	if strings.EqualFold(column.DataType, "USER-DEFINED") {
		column.DataType = udtName
	}
	return column
}
