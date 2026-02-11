package application

import (
	"fmt"

	"go-db-migrator/domain/entity"
	"go-db-migrator/domain/rule"
)

type MappingService struct{}

func NewMappingService() *MappingService {
	return &MappingService{}
}

func (s *MappingService) ValidateTableMappings(
	mappings []entity.TableMapping,
	originSchema *entity.SchemaInfo,
	targetSchema *entity.SchemaInfo,
) []string {
	var errors []string
	originTables := tableSet(originSchema)
	targetTables := tableSet(targetSchema)

	for _, m := range mappings {
		if _, ok := originTables[m.OriginTable]; !ok {
			errors = append(errors, fmt.Sprintf("origin table '%s' does not exist", m.OriginTable))
		}
		if _, ok := targetTables[m.TargetTable]; !ok {
			errors = append(errors, fmt.Sprintf("target table '%s' does not exist", m.TargetTable))
		}
		if len(m.ColumnMappings) == 0 {
			errors = append(errors, fmt.Sprintf("mapping %s -> %s has no column mappings", m.OriginTable, m.TargetTable))
		}

		originCols := columnSet(originSchema, m.OriginTable)
		targetCols := columnSet(targetSchema, m.TargetTable)

		for _, cm := range m.ColumnMappings {
			if _, ok := originCols[cm.OriginColumn]; !ok {
				errors = append(errors, fmt.Sprintf("origin column '%s.%s' does not exist", m.OriginTable, cm.OriginColumn))
			}
			if _, ok := targetCols[cm.TargetColumn]; !ok {
				errors = append(errors, fmt.Sprintf("target column '%s.%s' does not exist", m.TargetTable, cm.TargetColumn))
			}

			if cm.HasMismatch && len(cm.TransformRules) == 0 {
				errors = append(errors, fmt.Sprintf(
					"column %s.%s -> %s.%s has type mismatch but no transform rules",
					m.OriginTable, cm.OriginColumn, m.TargetTable, cm.TargetColumn))
			}

			if len(cm.TransformRules) > 0 {
				ruleErrors := rule.ValidateRules(cm.TransformRules)
				for _, re := range ruleErrors {
					errors = append(errors, fmt.Sprintf(
						"%s.%s -> %s.%s: %s",
						m.OriginTable, cm.OriginColumn, m.TargetTable, cm.TargetColumn, re))
				}
			}
		}
	}

	return errors
}

func (s *MappingService) DetectTypeMismatches(mapping entity.TableMapping) []entity.ColumnMapping {
	var mismatched []entity.ColumnMapping
	for _, cm := range mapping.ColumnMappings {
		if rule.DetectMismatch(cm.OriginType, cm.TargetType) {
			cm.HasMismatch = true
			mismatched = append(mismatched, cm)
		}
	}
	return mismatched
}

// Matches columns by name (case-insensitive) between origin and target tables.
func (s *MappingService) AutoMapColumns(
	originTable entity.TableInfo,
	targetTable entity.TableInfo,
) []entity.ColumnMapping {
	var mappings []entity.ColumnMapping

	targetByName := make(map[string]entity.ColumnInfo)
	for _, c := range targetTable.Columns {
		targetByName[toLower(c.Name)] = c
	}

	for _, oc := range originTable.Columns {
		if tc, ok := targetByName[toLower(oc.Name)]; ok {
			cm := entity.ColumnMapping{
				OriginColumn: oc.Name,
				TargetColumn: tc.Name,
				OriginType:   oc.DataType,
				TargetType:   tc.DataType,
				HasMismatch:  rule.DetectMismatch(oc.DataType, tc.DataType),
			}
			mappings = append(mappings, cm)
		}
	}

	return mappings
}

func tableSet(schema *entity.SchemaInfo) map[string]bool {
	set := make(map[string]bool)
	if schema != nil {
		for _, t := range schema.Tables {
			set[t.Name] = true
		}
	}
	return set
}

func columnSet(schema *entity.SchemaInfo, table string) map[string]bool {
	set := make(map[string]bool)
	if schema != nil {
		for _, t := range schema.Tables {
			if t.Name == table {
				for _, c := range t.Columns {
					set[c.Name] = true
				}
			}
		}
	}
	return set
}

func toLower(s string) string {
	result := make([]byte, len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		result[i] = c
	}
	return string(result)
}
