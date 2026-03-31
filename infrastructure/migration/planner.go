package migration

import (
	"fmt"
	"sort"
	"strings"

	"db-migrator/domain/entity"
	"db-migrator/domain/rule"
)

type stepGroup struct {
	targetTable string
	steps       []entity.MigrationStep
}

// When multiple origin tables map to the same target, the largest
// is migrated first (keeping its IDs). Groups are then ordered by the
// union of real FK and pseudo-FK dependencies between target tables.
func BuildPlan(
	mappings []entity.TableMapping,
	originSchema *entity.SchemaInfo,
	draft entity.TargetSchemaDraft,
) (entity.MigrationPlan, error) {
	rowCounts := make(map[string]int64)
	draftByName := make(map[string]entity.TargetTableDraft, len(draft.Tables))
	fkDeps := make(map[string][]string)

	for _, t := range originSchema.Tables {
		rowCounts[t.Name] = t.RowCount
	}
	for _, table := range draft.Tables {
		draftByName[table.Name] = table
	}

	if err := validatePseudoForeignKeys(mappings, draftByName); err != nil {
		return entity.MigrationPlan{}, err
	}

	targetForOrigin := make(map[string]string, len(mappings))
	for _, m := range mappings {
		targetForOrigin[m.OriginTable] = m.TargetTable
	}

	for _, t := range originSchema.Tables {
		targetName, ok := targetForOrigin[t.Name]
		if !ok {
			continue
		}
		for _, fk := range t.ForeignKeys {
			refTarget, ok := targetForOrigin[fk.ReferencedTable]
			if ok && refTarget != targetName {
				fkDeps[targetName] = appendUnique(fkDeps[targetName], refTarget)
			}
		}
	}

	groups := make(map[string][]entity.TableMapping)
	for _, m := range mappings {
		groups[m.TargetTable] = append(groups[m.TargetTable], m)
	}

	for targetTable := range groups {
		draftTable, ok := draftByName[targetTable]
		if !ok {
			continue
		}
		for _, pseudo := range draftTable.PseudoForeignKeys {
			if pseudo.ReferencedTable == targetTable {
				return entity.MigrationPlan{}, fmt.Errorf(
					"pseudo foreign key %s on %s is self-referential and is not supported",
					pseudo.Name,
					targetTable,
				)
			}
			if _, ok := groups[pseudo.ReferencedTable]; ok {
				fkDeps[targetTable] = appendUnique(fkDeps[targetTable], pseudo.ReferencedTable)
			}
		}
	}

	var stepGroups []stepGroup
	for targetTable, group := range groups {
		sort.Slice(group, func(i, j int) bool {
			return rowCounts[group[i].OriginTable] > rowCounts[group[j].OriginTable]
		})

		draftTable := draftByName[targetTable]
		var steps []entity.MigrationStep
		for i, m := range group {
			pseudoSpecs, err := compilePseudoFKPlansForMapping(m, draftTable, draftByName, mappings, originSchema)
			if err != nil {
				return entity.MigrationPlan{}, err
			}
			steps = append(steps, entity.MigrationStep{
				TableMapping:      m,
				OriginRowCount:    rowCounts[m.OriginTable],
				IsLargest:         i == 0 && len(group) > 1,
				PseudoForeignKeys: pseudoSpecs,
			})
		}
		stepGroups = append(stepGroups, stepGroup{targetTable: targetTable, steps: steps})
	}

	sorted, err := topoSort(stepGroups, fkDeps)
	if err != nil {
		return entity.MigrationPlan{}, err
	}

	var plan entity.MigrationPlan
	order := 1
	for _, sg := range sorted {
		for _, step := range sg.steps {
			step.Order = order
			plan.Steps = append(plan.Steps, step)
			order++
		}
	}

	return plan, nil
}

func validatePseudoForeignKeys(
	mappings []entity.TableMapping,
	draftByName map[string]entity.TargetTableDraft,
) error {
	var errors []string
	mappingsByTarget := make(map[string][]entity.TableMapping)
	for _, mapping := range mappings {
		mappingsByTarget[mapping.TargetTable] = append(mappingsByTarget[mapping.TargetTable], mapping)
	}

	for _, table := range draftByName {
		realFKByTuple := make(map[string]entity.TargetFKDraft, len(table.ForeignKeys))
		for _, fk := range table.ForeignKeys {
			realFKByTuple[tupleKey(fk.LocalColumns())] = fk
		}
		pseudoByTuple := make(map[string]entity.TargetPseudoFKDraft)

		for _, pseudo := range table.PseudoForeignKeys {
			if strings.TrimSpace(pseudo.Name) == "" {
				errors = append(errors, fmt.Sprintf("pseudo foreign key on %s must have a name", table.Name))
			}
			if len(pseudo.Columns) == 0 {
				errors = append(errors, fmt.Sprintf("pseudo foreign key %s on %s must include at least one local column", pseudo.Name, table.Name))
				continue
			}
			referencedTable, ok := draftByName[pseudo.ReferencedTable]
			if !ok {
				errors = append(errors, fmt.Sprintf("pseudo foreign key %s on %s references unknown target table %s", pseudo.Name, table.Name, pseudo.ReferencedTable))
				continue
			}
			if pseudo.ReferencedTable == table.Name {
				errors = append(errors, fmt.Sprintf("pseudo foreign key %s on %s is self-referential and is not supported", pseudo.Name, table.Name))
			}
			if len(referencedTable.PrimaryKey) == 0 {
				errors = append(errors, fmt.Sprintf("pseudo foreign key %s on %s references %s, which has no primary key", pseudo.Name, table.Name, pseudo.ReferencedTable))
			}
			if len(referencedTable.PrimaryKey) != len(pseudo.Columns) {
				errors = append(errors, fmt.Sprintf(
					"pseudo foreign key %s on %s has %d local columns but referenced table %s primary key has %d columns",
					pseudo.Name,
					table.Name,
					len(pseudo.Columns),
					pseudo.ReferencedTable,
					len(referencedTable.PrimaryKey),
				))
			}

			switch pseudo.OnMissingAction {
			case entity.PseudoFKOnMissingKeepOld, entity.PseudoFKOnMissingSetNull:
			default:
				errors = append(errors, fmt.Sprintf("pseudo foreign key %s on %s uses unsupported missing-row action %q", pseudo.Name, table.Name, pseudo.OnMissingAction))
			}

			if pseudo.CreateRealConstraint && pseudo.OnMissingAction != entity.PseudoFKOnMissingSetNull {
				errors = append(errors, fmt.Sprintf("pseudo foreign key %s on %s must use set_null when creating a real constraint", pseudo.Name, table.Name))
			}

			for i, localColumn := range pseudo.Columns {
				localInfo, ok := findDraftColumn(table, localColumn)
				if !ok {
					errors = append(errors, fmt.Sprintf("pseudo foreign key %s on %s references unknown local column %s", pseudo.Name, table.Name, localColumn))
					continue
				}
				if pseudo.OnMissingAction == entity.PseudoFKOnMissingSetNull && !localInfo.IsNullable {
					errors = append(errors, fmt.Sprintf("pseudo foreign key %s on %s cannot set NULL for non-nullable column %s", pseudo.Name, table.Name, localColumn))
				}
				if i >= len(referencedTable.PrimaryKey) {
					continue
				}
				remoteInfo, ok := findDraftColumn(referencedTable, referencedTable.PrimaryKey[i])
				if !ok {
					errors = append(errors, fmt.Sprintf("pseudo foreign key %s on %s references missing primary key column %s.%s", pseudo.Name, table.Name, pseudo.ReferencedTable, referencedTable.PrimaryKey[i]))
					continue
				}
				if !pseudoFKTypesCompatible(localInfo.DataType, remoteInfo.DataType) {
					errors = append(errors, fmt.Sprintf(
						"pseudo foreign key %s on %s maps %s (%s) to %s.%s (%s), but the types are incompatible",
						pseudo.Name,
						table.Name,
						localColumn,
						localInfo.DataType,
						pseudo.ReferencedTable,
						remoteInfo.Name,
						remoteInfo.DataType,
					))
				}
			}

			tuple := tupleKey(pseudo.Columns)
			if realFK, ok := realFKByTuple[tuple]; ok {
				remotePK := append([]string(nil), referencedTable.PrimaryKey...)
				if realFK.ReferencedTable != pseudo.ReferencedTable || !equalOrderedStrings(realFK.RemoteColumns(), remotePK) {
					errors = append(errors, fmt.Sprintf("pseudo foreign key %s on %s conflicts with real foreign key %s on the same local tuple (%s)", pseudo.Name, table.Name, realFK.Name, strings.Join(pseudo.Columns, ", ")))
				} else {
					errors = append(errors, fmt.Sprintf("pseudo foreign key %s on %s duplicates real foreign key %s on local tuple (%s)", pseudo.Name, table.Name, realFK.Name, strings.Join(pseudo.Columns, ", ")))
				}
			}
			if other, ok := pseudoByTuple[tuple]; ok {
				if other.ReferencedTable != pseudo.ReferencedTable {
					errors = append(errors, fmt.Sprintf("pseudo foreign key %s on %s conflicts with pseudo foreign key %s on the same local tuple (%s)", pseudo.Name, table.Name, other.Name, strings.Join(pseudo.Columns, ", ")))
				} else {
					errors = append(errors, fmt.Sprintf("pseudo foreign key %s on %s duplicates pseudo foreign key %s on local tuple (%s)", pseudo.Name, table.Name, other.Name, strings.Join(pseudo.Columns, ", ")))
				}
			} else {
				pseudoByTuple[tuple] = pseudo
			}

			for _, mapping := range mappingsByTarget[table.Name] {
				originColumns, err := mappingOriginColumnsForTargetColumns(mapping, pseudo.Columns)
				if err != nil {
					errors = append(errors, fmt.Sprintf("pseudo foreign key %s on %s: %v", pseudo.Name, table.Name, err))
					continue
				}
				if len(originColumns) != len(pseudo.Columns) {
					errors = append(errors, fmt.Sprintf("pseudo foreign key %s on %s must map directly from origin columns in every mapping (%s -> %s)", pseudo.Name, table.Name, mapping.OriginTable, mapping.TargetTable))
				}
			}
		}
	}

	if len(errors) == 0 {
		return nil
	}
	sort.Strings(errors)
	return fmt.Errorf(strings.Join(errors, "; "))
}

func compilePseudoFKPlansForMapping(
	mapping entity.TableMapping,
	draftTable entity.TargetTableDraft,
	draftByName map[string]entity.TargetTableDraft,
	allMappings []entity.TableMapping,
	originSchema *entity.SchemaInfo,
) ([]entity.CompiledPseudoFKPlan, error) {
	if len(draftTable.PseudoForeignKeys) == 0 {
		return nil, nil
	}

	var plans []entity.CompiledPseudoFKPlan
	for _, pseudo := range draftTable.PseudoForeignKeys {
		originColumns, err := mappingOriginColumnsForTargetColumns(mapping, pseudo.Columns)
		if err != nil {
			return nil, fmt.Errorf("compile pseudo foreign key %s for %s -> %s: %w", pseudo.Name, mapping.OriginTable, mapping.TargetTable, err)
		}

		referencedDraft, ok := draftByName[pseudo.ReferencedTable]
		if !ok {
			return nil, fmt.Errorf("compile pseudo foreign key %s for %s -> %s: referenced table %s not found", pseudo.Name, mapping.OriginTable, mapping.TargetTable, pseudo.ReferencedTable)
		}

		referencedOriginLookups := compatibleReferencedOriginLookups(
			allMappings,
			originSchema,
			pseudo.ReferencedTable,
			referencedDraft.PrimaryKey,
			originColumns,
		)

		plans = append(plans, entity.CompiledPseudoFKPlan{
			IssueID:                 pseudoPartialTupleIssueID(mapping, pseudo),
			Name:                    pseudo.Name,
			TargetTable:             mapping.TargetTable,
			LocalTargetColumns:      append([]string(nil), pseudo.Columns...),
			LocalOriginColumns:      append([]string(nil), originColumns...),
			ReferencedTargetTable:   pseudo.ReferencedTable,
			ReferencedTargetPK:      append([]string(nil), referencedDraft.PrimaryKey...),
			ReferencedOriginTables:  referencedOriginTables(referencedOriginLookups),
			ReferencedOriginLookups: referencedOriginLookups,
			OnMissingAction:         pseudo.OnMissingAction,
			CreateRealConstraint:    pseudo.CreateRealConstraint,
			PartialNullResolution:   resolutionForIssue(mapping.TupleResolutions, pseudoPartialTupleIssueID(mapping, pseudo), originColumns, pseudo.Columns),
		})
	}
	return plans, nil
}

func compatibleReferencedOriginLookups(
	mappings []entity.TableMapping,
	originSchema *entity.SchemaInfo,
	referencedTarget string,
	referencedTargetPK []string,
	localOriginColumns []string,
) []entity.PseudoFKOriginLookup {
	if len(referencedTargetPK) == 0 || len(localOriginColumns) == 0 || len(referencedTargetPK) != len(localOriginColumns) {
		return nil
	}

	originPKs := originPKMap(originSchema)
	localOriginByTargetPK := make(map[string]string, len(referencedTargetPK))
	for index, targetPKColumn := range referencedTargetPK {
		localOriginByTargetPK[targetPKColumn] = localOriginColumns[index]
	}

	var compatible []entity.PseudoFKOriginLookup
	for _, mapping := range mappings {
		if mapping.TargetTable != referencedTarget {
			continue
		}
		originPK := originPKs[mapping.OriginTable]
		if len(originPK) != len(referencedTargetPK) {
			continue
		}

		lookupColumns, ok := localOriginColumnsForReferencedPK(mapping, originPK, localOriginByTargetPK)
		if !ok {
			continue
		}

		compatible = append(compatible, entity.PseudoFKOriginLookup{
			OriginTable:        mapping.OriginTable,
			LocalOriginColumns: lookupColumns,
		})
	}
	sort.Slice(compatible, func(i, j int) bool {
		return compatible[i].OriginTable < compatible[j].OriginTable
	})
	return compatible
}

func localOriginColumnsForReferencedPK(
	mapping entity.TableMapping,
	originPK []string,
	localOriginByTargetPK map[string]string,
) ([]string, bool) {
	targetByOrigin := make(map[string]string, len(mapping.ColumnMappings))
	for _, columnMapping := range mapping.ColumnMappings {
		if _, exists := targetByOrigin[columnMapping.OriginColumn]; exists {
			return nil, false
		}
		targetByOrigin[columnMapping.OriginColumn] = columnMapping.TargetColumn
	}

	lookupColumns := make([]string, 0, len(originPK))
	for _, originPKColumn := range originPK {
		targetColumn, ok := targetByOrigin[originPKColumn]
		if !ok {
			return nil, false
		}
		localOriginColumn, ok := localOriginByTargetPK[targetColumn]
		if !ok {
			return nil, false
		}
		lookupColumns = append(lookupColumns, localOriginColumn)
	}
	return lookupColumns, true
}

func referencedOriginTables(lookups []entity.PseudoFKOriginLookup) []string {
	if len(lookups) == 0 {
		return nil
	}

	tables := make([]string, 0, len(lookups))
	for _, lookup := range lookups {
		tables = append(tables, lookup.OriginTable)
	}
	return tables
}

func originPKMap(schema *entity.SchemaInfo) map[string][]string {
	result := make(map[string][]string)
	if schema == nil {
		return result
	}
	for _, table := range schema.Tables {
		if len(table.PrimaryKey) == 0 {
			continue
		}
		result[table.Name] = append([]string(nil), table.PrimaryKey...)
	}
	return result
}

func pseudoPartialTupleIssueID(mapping entity.TableMapping, pseudo entity.TargetPseudoFKDraft) string {
	return fmt.Sprintf(
		"pseudo_fk_partial_tuple:%s:%s:%s:%s",
		mapping.OriginTable,
		mapping.TargetTable,
		pseudo.Name,
		tupleKey(pseudo.Columns),
	)
}

func resolutionForIssue(
	resolutions []entity.TupleResolutionRule,
	issueID string,
	originColumns []string,
	targetColumns []string,
) string {
	for _, resolution := range resolutions {
		if resolution.IssueID != "" && resolution.IssueID == issueID {
			return resolution.Resolution
		}
		if equalOrderedStrings(resolution.OriginColumns, originColumns) &&
			equalOrderedStrings(resolution.TargetColumns, targetColumns) {
			return resolution.Resolution
		}
	}
	return ""
}

func mappingOriginColumnsForTargetColumns(mapping entity.TableMapping, targetColumns []string) ([]string, error) {
	originColumns := make([]string, 0, len(targetColumns))
	for _, targetColumn := range targetColumns {
		var matches []string
		for _, columnMapping := range mapping.ColumnMappings {
			if columnMapping.TargetColumn == targetColumn {
				matches = append(matches, columnMapping.OriginColumn)
			}
		}
		switch len(matches) {
		case 0:
			return nil, fmt.Errorf("mapping %s -> %s does not map target column %s directly from an origin column", mapping.OriginTable, mapping.TargetTable, targetColumn)
		case 1:
			originColumns = append(originColumns, matches[0])
		default:
			return nil, fmt.Errorf("mapping %s -> %s maps target column %s from multiple origin columns", mapping.OriginTable, mapping.TargetTable, targetColumn)
		}
	}
	return originColumns, nil
}

func findDraftColumn(table entity.TargetTableDraft, name string) (entity.TargetColumnDraft, bool) {
	for _, column := range table.Columns {
		if column.Name == name {
			return column, true
		}
	}
	return entity.TargetColumnDraft{}, false
}

func pseudoFKTypesCompatible(left, right string) bool {
	leftCat := rule.NormalizeType(left)
	rightCat := rule.NormalizeType(right)
	if leftCat == "unknown" || rightCat == "unknown" {
		return strings.EqualFold(strings.TrimSpace(left), strings.TrimSpace(right))
	}
	return leftCat == rightCat
}

func topoSort(groups []stepGroup, deps map[string][]string) ([]stepGroup, error) {
	groupMap := make(map[string]stepGroup, len(groups))
	for _, group := range groups {
		groupMap[group.targetTable] = group
	}

	visiting := make(map[string]bool, len(groupMap))
	visited := make(map[string]bool, len(groupMap))
	path := make([]string, 0, len(groupMap))
	var result []stepGroup

	var visit func(string) error
	visit = func(table string) error {
		if visited[table] {
			return nil
		}
		if visiting[table] {
			cycleStart := 0
			for i, entry := range path {
				if entry == table {
					cycleStart = i
					break
				}
			}
			cycle := append(append([]string(nil), path[cycleStart:]...), table)
			return fmt.Errorf("foreign-key dependency cycle detected: %s", strings.Join(cycle, " -> "))
		}

		visiting[table] = true
		path = append(path, table)
		nextDeps := append([]string(nil), deps[table]...)
		sort.Strings(nextDeps)
		for _, dep := range nextDeps {
			if _, exists := groupMap[dep]; !exists {
				continue
			}
			if err := visit(dep); err != nil {
				return err
			}
		}
		path = path[:len(path)-1]
		visiting[table] = false
		visited[table] = true

		if group, exists := groupMap[table]; exists {
			result = append(result, group)
		}
		return nil
	}

	names := make([]string, 0, len(groupMap))
	for name := range groupMap {
		names = append(names, name)
	}
	sort.Strings(names)

	for _, name := range names {
		if err := visit(name); err != nil {
			return nil, err
		}
	}

	return result, nil
}

func appendUnique(slice []string, value string) []string {
	for _, existing := range slice {
		if existing == value {
			return slice
		}
	}
	return append(slice, value)
}

func equalOrderedStrings(left, right []string) bool {
	if len(left) != len(right) {
		return false
	}
	for i := range left {
		if left[i] != right[i] {
			return false
		}
	}
	return true
}

func tupleKey(columns []string) string {
	return strings.Join(columns, "\x00")
}
