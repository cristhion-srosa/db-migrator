package migration

import (
	"sort"

	"go-db-migrator/domain/entity"
)

type stepGroup struct {
	targetTable string
	steps       []entity.MigrationStep
}

// When multiple origin tables map to the same target, the largest
// is migrated first (keeping its IDs) and the rest follow.
// Steps are then ordered by FK dependencies between target tables.
func BuildPlan(mappings []entity.TableMapping, originSchema *entity.SchemaInfo) entity.MigrationPlan {
	rowCounts := make(map[string]int64)
	fkDeps := make(map[string][]string)

	for _, t := range originSchema.Tables {
		rowCounts[t.Name] = t.RowCount
	}

	targetForOrigin := make(map[string]string)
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

	var stepGroups []stepGroup
	for targetTable, group := range groups {
		sort.Slice(group, func(i, j int) bool {
			return rowCounts[group[i].OriginTable] > rowCounts[group[j].OriginTable]
		})

		var steps []entity.MigrationStep
		for i, m := range group {
			steps = append(steps, entity.MigrationStep{
				TableMapping:   m,
				OriginRowCount: rowCounts[m.OriginTable],
				IsLargest:      i == 0 && len(group) > 1,
			})
		}
		stepGroups = append(stepGroups, stepGroup{targetTable: targetTable, steps: steps})
	}

	sorted := topoSort(stepGroups, fkDeps)

	var plan entity.MigrationPlan
	order := 1
	for _, sg := range sorted {
		for _, step := range sg.steps {
			step.Order = order
			plan.Steps = append(plan.Steps, step)
			order++
		}
	}

	return plan
}

func topoSort(groups []stepGroup, deps map[string][]string) []stepGroup {
	groupMap := make(map[string]stepGroup)
	for _, g := range groups {
		groupMap[g.targetTable] = g
	}

	visited := make(map[string]bool)
	var result []stepGroup

	var visit func(table string)
	visit = func(table string) {
		if visited[table] {
			return
		}
		visited[table] = true

		for _, dep := range deps[table] {
			if _, exists := groupMap[dep]; exists {
				visit(dep)
			}
		}

		if g, exists := groupMap[table]; exists {
			result = append(result, g)
		}
	}

	names := make([]string, 0, len(groupMap))
	for name := range groupMap {
		names = append(names, name)
	}
	sort.Strings(names)

	for _, name := range names {
		visit(name)
	}

	return result
}

func appendUnique(slice []string, val string) []string {
	for _, s := range slice {
		if s == val {
			return slice
		}
	}
	return append(slice, val)
}
