package application

import (
	"fmt"
	"strings"

	"db-migrator/domain/entity"
	"db-migrator/domain/rule"
	"db-migrator/infrastructure/migration"
)

type MappingService struct{}

func NewMappingService() *MappingService {
	return &MappingService{}
}

func (s *MappingService) ValidateTableMappings(
	mappings []entity.TableMapping,
	originSchema *entity.SchemaInfo,
	draft entity.TargetSchemaDraft,
) []string {
	var errors []string
	targetSchema := NewSchemaService().DraftToSchemaInfo(draft)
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

			if cm.HasMismatch && len(cm.TransformRules) == 0 && strings.TrimSpace(cm.TransformExpression) == "" {
				errors = append(errors, fmt.Sprintf(
					"column %s.%s -> %s.%s has type mismatch but no transform rules",
					m.OriginTable, cm.OriginColumn, m.TargetTable, cm.TargetColumn))
			}

			if strings.TrimSpace(cm.TransformExpression) != "" {
				if err := rule.ValidateExpression(cm.TransformExpression); err != nil {
					errors = append(errors, fmt.Sprintf(
						"%s.%s -> %s.%s: invalid transform expression: %v",
						m.OriginTable, cm.OriginColumn, m.TargetTable, cm.TargetColumn, err))
				}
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

	if len(errors) == 0 {
		if _, err := migration.BuildPlan(mappings, originSchema, draft); err != nil {
			errors = append(errors, err.Error())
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
			mappings = append(mappings, buildColumnMapping(oc, tc))
		}
	}

	return mappings
}

func (s *MappingService) AutoMapColumnsFromDraft(
	originTable entity.TableInfo,
	targetTable entity.TargetTableDraft,
) []entity.ColumnMapping {
	var mappings []entity.ColumnMapping

	targetByName := make(map[string]entity.TargetColumnDraft)
	targetByOriginName := make(map[string]entity.TargetColumnDraft)
	for _, c := range targetTable.Columns {
		targetByName[toLower(c.Name)] = c
		if c.OriginName != "" {
			targetByOriginName[toLower(c.OriginName)] = c
		}
	}

	for _, oc := range originTable.Columns {
		if tc, ok := targetByName[toLower(oc.Name)]; ok {
			mappings = append(mappings, buildDraftColumnMapping(oc, tc))
			continue
		}
		if tc, ok := targetByOriginName[toLower(oc.Name)]; ok {
			mappings = append(mappings, buildDraftColumnMapping(oc, tc))
		}
	}

	return mappings
}

// SuggestTransformRules returns sensible default rules for common type
// mismatches. Always starts with "convert" (auto-conversion) and adds
// explicit fallback rules for known patterns.
func (s *MappingService) SuggestTransformRules(originType, targetType string) []entity.TransformRule {
	originCat := rule.NormalizeType(originType)
	targetCat := rule.NormalizeType(targetType)
	boundedLength, hasBoundedLength := targetStringLengthLimit(targetType)

	rules := []entity.TransformRule{
		{MatchType: "convert"},
	}

	switch {
	case originCat == "string" && targetCat == "bool":
		rules = append(rules,
			entity.TransformRule{MatchType: "regex", OriginValue: `(?i)^(s|sim|yes|y|true|t|1)$`, TargetValue: "true"},
			entity.TransformRule{MatchType: "regex", OriginValue: `(?i)^(n|nao|não|no|false|f|0)$`, TargetValue: "false"},
			entity.TransformRule{MatchType: "default", OriginValue: "*", TargetValue: rule.TransformTargetValueNull},
		)
	case strings.EqualFold(strings.TrimSpace(targetType), "uuid"):
		rules = append(rules,
			entity.TransformRule{MatchType: "regex", OriginValue: `(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[1-8][0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`, TargetValue: rule.TransformTargetValueKeep},
			entity.TransformRule{MatchType: "default", OriginValue: "*", TargetValue: rule.TransformTargetValueNull},
		)
	case hasBoundedLength:
		rules = append(rules,
			entity.TransformRule{MatchType: "regex", OriginValue: fmt.Sprintf(`(?s)^.{0,%d}$`, boundedLength), TargetValue: rule.TransformTargetValueKeep},
			entity.TransformRule{MatchType: "default", OriginValue: "*", TargetValue: rule.TransformTargetValueNull},
		)
	case targetCat == "int":
		rules = append(rules,
			entity.TransformRule{MatchType: "default", OriginValue: "*", TargetValue: rule.TransformTargetValueNull},
		)
	case targetCat == "float":
		rules = append(rules,
			entity.TransformRule{MatchType: "default", OriginValue: "*", TargetValue: rule.TransformTargetValueNull},
		)
	case targetCat == "bool":
		rules = append(rules,
			entity.TransformRule{MatchType: "default", OriginValue: "*", TargetValue: rule.TransformTargetValueNull},
		)
	default:
		rules = append(rules,
			entity.TransformRule{MatchType: "default", OriginValue: "*", TargetValue: rule.TransformTargetValueNull},
		)
	}

	return rules
}

// AutoMapTables matches origin tables to target tables by stripping common
// prefixes (empresa_, tbl_, tb_, t_) and comparing names case-insensitively.
// Also auto-maps columns for each matched pair.
func (s *MappingService) AutoMapTables(
	origin *entity.SchemaInfo,
	target *entity.SchemaInfo,
) []entity.TableMapping {
	// Index target tables by normalized name
	targetByNorm := make(map[string]entity.TableInfo)
	for _, t := range target.Tables {
		targetByNorm[normalizeTableName(t.Name)] = t
	}

	var mappings []entity.TableMapping
	for _, ot := range origin.Tables {
		normOrigin := normalizeTableName(ot.Name)
		if tt, ok := targetByNorm[normOrigin]; ok {
			cols := s.AutoMapColumns(ot, tt)
			mappings = append(mappings, entity.TableMapping{
				ID:             fmt.Sprintf("%s->%s", ot.Name, tt.Name),
				OriginTable:    ot.Name,
				TargetTable:    tt.Name,
				ColumnMappings: cols,
			})
		}
	}

	return mappings
}

func (s *MappingService) AutoMapTablesFromDraft(
	origin *entity.SchemaInfo,
	draft entity.TargetSchemaDraft,
) []entity.TableMapping {
	targetByNorm := make(map[string]entity.TargetTableDraft)
	targetByOriginName := make(map[string]entity.TargetTableDraft)
	for _, t := range draft.Tables {
		targetByNorm[normalizeTableName(t.Name)] = t
		if t.OriginName != "" {
			targetByOriginName[toLower(t.OriginName)] = t
		}
	}

	var mappings []entity.TableMapping
	for _, ot := range origin.Tables {
		normOrigin := normalizeTableName(ot.Name)
		if tt, ok := targetByNorm[normOrigin]; ok {
			mappings = append(mappings, entity.TableMapping{
				ID:             fmt.Sprintf("%s->%s", ot.Name, tt.Name),
				OriginTable:    ot.Name,
				TargetTable:    tt.Name,
				ColumnMappings: s.AutoMapColumnsFromDraft(ot, tt),
			})
			continue
		}
		if tt, ok := targetByOriginName[toLower(ot.Name)]; ok {
			mappings = append(mappings, entity.TableMapping{
				ID:             fmt.Sprintf("%s->%s", ot.Name, tt.Name),
				OriginTable:    ot.Name,
				TargetTable:    tt.Name,
				ColumnMappings: s.AutoMapColumnsFromDraft(ot, tt),
			})
		}
	}

	return mappings
}

var tablePrefixes = []string{"empresa_", "tbl_", "tb_", "t_"}

func normalizeTableName(name string) string {
	lower := strings.ToLower(name)
	for _, prefix := range tablePrefixes {
		if strings.HasPrefix(lower, prefix) {
			return strings.TrimPrefix(lower, prefix)
		}
	}
	return lower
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

func buildColumnMapping(origin, target entity.ColumnInfo) entity.ColumnMapping {
	return entity.ColumnMapping{
		OriginColumn: origin.Name,
		TargetColumn: target.Name,
		OriginType:   origin.DataType,
		TargetType:   target.DataType,
		HasMismatch:  detectColumnMismatch(origin, target),
	}
}

func buildDraftColumnMapping(origin entity.ColumnInfo, target entity.TargetColumnDraft) entity.ColumnMapping {
	return buildColumnMapping(origin, entity.ColumnInfo{
		Name:            target.Name,
		DataType:        target.DataType,
		EnumType:        target.EnumType,
		IsNullable:      target.IsNullable,
		IsPrimaryKey:    target.IsPrimaryKey,
		IsAutoIncrement: target.AutoIncrement,
		DefaultValue:    target.DefaultValue,
		OrdinalPos:      target.OrdinalPos,
	})
}

func detectColumnMismatch(origin, target entity.ColumnInfo) bool {
	if origin.EnumType != "" && target.EnumType != "" {
		return false
	}
	return rule.DetectMismatch(origin.DataType, target.DataType)
}
