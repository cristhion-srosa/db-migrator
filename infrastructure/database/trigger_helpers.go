package database

import (
	"fmt"
	"strings"

	"db-migrator/domain/entity"
)

const (
	postgresTriggerRowBit      = 1 << 0
	postgresTriggerBeforeBit   = 1 << 1
	postgresTriggerInsertBit   = 1 << 2
	postgresTriggerDeleteBit   = 1 << 3
	postgresTriggerUpdateBit   = 1 << 4
	postgresTriggerTruncateBit = 1 << 5
	postgresTriggerInsteadBit  = 1 << 6
)

type postgresTriggerCatalogRow struct {
	Name                  string
	Table                 string
	TypeBits              int
	EnabledMode           string
	DefinitionSQL         string
	FunctionDefinitionSQL string
	IsInternal            bool
	ParentID              int64
	FunctionSchema        string
	FunctionName          string
}

type mysqlTriggerCatalogRow struct {
	Name        string
	Table       string
	Timing      string
	Event       string
	Statement   string
	Definer     string
	ActionOrder *int
}

func decodePostgresTriggerType(typeBits int) (string, []string, string, error) {
	var timing string
	switch {
	case typeBits&postgresTriggerBeforeBit != 0 && typeBits&postgresTriggerInsteadBit != 0:
		return "", nil, "", fmt.Errorf("postgres trigger type %d sets both BEFORE and INSTEAD OF bits", typeBits)
	case typeBits&postgresTriggerBeforeBit != 0:
		timing = "BEFORE"
	case typeBits&postgresTriggerInsteadBit != 0:
		timing = "INSTEAD OF"
	default:
		timing = "AFTER"
	}

	events := make([]string, 0, 4)
	if typeBits&postgresTriggerInsertBit != 0 {
		events = append(events, "INSERT")
	}
	if typeBits&postgresTriggerUpdateBit != 0 {
		events = append(events, "UPDATE")
	}
	if typeBits&postgresTriggerDeleteBit != 0 {
		events = append(events, "DELETE")
	}
	if typeBits&postgresTriggerTruncateBit != 0 {
		events = append(events, "TRUNCATE")
	}
	if len(events) == 0 {
		return "", nil, "", fmt.Errorf("postgres trigger type %d has no event bits", typeBits)
	}

	level := "STATEMENT"
	if typeBits&postgresTriggerRowBit != 0 {
		level = "ROW"
	}

	return timing, events, level, nil
}

func normalizePostgresTriggerEnabledMode(mode string) (string, error) {
	normalized := strings.ToUpper(strings.TrimSpace(mode))
	if normalized == "" {
		return "", nil
	}

	switch normalized {
	case "O":
		return "ORIGIN", nil
	case "D":
		return "DISABLED", nil
	case "R":
		return "REPLICA", nil
	case "A":
		return "ALWAYS", nil
	default:
		return "", fmt.Errorf("unsupported postgres trigger enabled mode %q", mode)
	}
}

func shouldIncludePostgresTrigger(isInternal bool, parentID int64) bool {
	if isInternal {
		return false
	}
	return parentID == 0
}

func normalizePostgresTrigger(row postgresTriggerCatalogRow) (entity.TriggerInfo, bool, error) {
	if !shouldIncludePostgresTrigger(row.IsInternal, row.ParentID) {
		return entity.TriggerInfo{}, false, nil
	}

	timing, events, level, err := decodePostgresTriggerType(row.TypeBits)
	if err != nil {
		return entity.TriggerInfo{}, false, err
	}
	enabledMode, err := normalizePostgresTriggerEnabledMode(row.EnabledMode)
	if err != nil {
		return entity.TriggerInfo{}, false, err
	}

	return entity.TriggerInfo{
		Name:                  row.Name,
		Table:                 row.Table,
		Timing:                timing,
		Events:                events,
		Level:                 level,
		EnabledMode:           enabledMode,
		DefinitionSQL:         row.DefinitionSQL,
		FunctionDefinitionSQL: strings.TrimSpace(row.FunctionDefinitionSQL),
		FunctionSchema:        row.FunctionSchema,
		FunctionName:          row.FunctionName,
	}, true, nil
}

func normalizeMySQLTriggerTiming(timing string) (string, error) {
	normalized := strings.ToUpper(strings.TrimSpace(timing))
	switch normalized {
	case "BEFORE", "AFTER":
		return normalized, nil
	default:
		return "", fmt.Errorf("unsupported mysql trigger timing %q", timing)
	}
}

func normalizeMySQLTriggerEvent(event string) (string, error) {
	normalized := strings.ToUpper(strings.TrimSpace(event))
	switch normalized {
	case "INSERT", "UPDATE", "DELETE":
		return normalized, nil
	default:
		return "", fmt.Errorf("unsupported mysql trigger event %q", event)
	}
}

func normalizeMySQLTrigger(row mysqlTriggerCatalogRow) (entity.TriggerInfo, error) {
	timing, err := normalizeMySQLTriggerTiming(row.Timing)
	if err != nil {
		return entity.TriggerInfo{}, err
	}
	event, err := normalizeMySQLTriggerEvent(row.Event)
	if err != nil {
		return entity.TriggerInfo{}, err
	}
	definitionSQL, err := buildMySQLTriggerDefinition(row)
	if err != nil {
		return entity.TriggerInfo{}, err
	}

	return entity.TriggerInfo{
		Name:          row.Name,
		Table:         row.Table,
		Timing:        timing,
		Events:        []string{event},
		Level:         "ROW",
		DefinitionSQL: definitionSQL,
		Definer:       strings.TrimSpace(row.Definer),
		ActionOrder:   cloneOptionalInt(row.ActionOrder),
	}, nil
}

func buildMySQLTriggerDefinition(row mysqlTriggerCatalogRow) (string, error) {
	if strings.TrimSpace(row.Name) == "" {
		return "", fmt.Errorf("mysql trigger name is required")
	}
	if strings.TrimSpace(row.Table) == "" {
		return "", fmt.Errorf("mysql trigger table is required")
	}

	timing, err := normalizeMySQLTriggerTiming(row.Timing)
	if err != nil {
		return "", err
	}
	event, err := normalizeMySQLTriggerEvent(row.Event)
	if err != nil {
		return "", err
	}

	statement := strings.TrimSpace(row.Statement)
	if statement == "" {
		return "", fmt.Errorf("mysql trigger statement is required")
	}

	parts := []string{"CREATE"}
	if clause, ok, err := buildMySQLDefinerClause(row.Definer); err != nil {
		return "", err
	} else if ok {
		parts = append(parts, clause)
	}
	parts = append(parts,
		"TRIGGER",
		quoteMySQLIdentifier(row.Name),
		timing,
		event,
		"ON",
		quoteMySQLIdentifier(row.Table),
		"FOR EACH ROW",
		statement,
	)

	return strings.Join(parts, " "), nil
}

func buildMySQLDefinerClause(definer string) (string, bool, error) {
	trimmed := strings.TrimSpace(definer)
	if trimmed == "" {
		return "", false, nil
	}

	sep := strings.LastIndex(trimmed, "@")
	if sep <= 0 || sep == len(trimmed)-1 {
		return "", false, fmt.Errorf("mysql trigger definer %q is malformed", definer)
	}

	user := trimmed[:sep]
	host := trimmed[sep+1:]
	return fmt.Sprintf("DEFINER=%s@%s", quoteMySQLIdentifier(user), quoteMySQLIdentifier(host)), true, nil
}

func quoteMySQLIdentifier(identifier string) string {
	return "`" + strings.ReplaceAll(identifier, "`", "``") + "`"
}

func cloneOptionalInt(value *int) *int {
	if value == nil {
		return nil
	}
	cloned := *value
	return &cloned
}
