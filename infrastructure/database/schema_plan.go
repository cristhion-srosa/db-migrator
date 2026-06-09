package database

import (
	"context"
	"fmt"
	"strings"

	"db-migrator/domain/entity"
	"db-migrator/domain/rule"
)

type schemaDialect struct {
	driver string
	quote  func(string) string
}

func (a *MySQLAdapter) Driver() string {
	return "mysql"
}

func (a *PostgresAdapter) Driver() string {
	return "postgres"
}

func (a *MySQLAdapter) RenderSchemaPlan(live *entity.SchemaInfo, draft entity.TargetSchemaDraft, plan entity.SchemaChangePlan) (entity.SchemaChangePlan, error) {
	return renderSchemaPlan(schemaDialect{driver: a.Driver(), quote: quoteMySQL}, live, draft, plan)
}

func (a *PostgresAdapter) RenderSchemaPlan(live *entity.SchemaInfo, draft entity.TargetSchemaDraft, plan entity.SchemaChangePlan) (entity.SchemaChangePlan, error) {
	return renderSchemaPlan(schemaDialect{driver: a.Driver(), quote: quotePostgres}, live, draft, plan)
}

func (a *MySQLAdapter) ApplySchemaPlan(ctx context.Context, plan entity.SchemaChangePlan) error {
	return execSchemaSQL(ctx, a.execer(), plan.ForwardSQL)
}

func (a *PostgresAdapter) ApplySchemaPlan(ctx context.Context, plan entity.SchemaChangePlan) error {
	return execSchemaSQL(ctx, a.execer(), plan.ForwardSQL)
}

func (a *MySQLAdapter) RollbackSchemaPlan(ctx context.Context, plan entity.SchemaChangePlan) error {
	return execSchemaSQL(ctx, a.execer(), plan.RollbackSQL)
}

func (a *PostgresAdapter) RollbackSchemaPlan(ctx context.Context, plan entity.SchemaChangePlan) error {
	return execSchemaSQL(ctx, a.execer(), plan.RollbackSQL)
}

func renderSchemaPlan(
	dialect schemaDialect,
	live *entity.SchemaInfo,
	draft entity.TargetSchemaDraft,
	plan entity.SchemaChangePlan,
) (entity.SchemaChangePlan, error) {
	liveByName := make(map[string]entity.TableInfo)
	for _, table := range live.Tables {
		liveByName[table.Name] = table
	}
	liveEnumsByName := mapEnumInfoByName(live.Enums)
	draftByName := make(map[string]entity.TargetTableDraft)
	for _, table := range draft.Tables {
		table.ForeignKeys = append(append([]entity.TargetFKDraft(nil), table.ForeignKeys...), synthesizedPseudoForeignKeys(table, draft.Tables)...)
		draftByName[table.Name] = table
	}
	draftEnumsByName := mapEnumInfoByName(draft.Enums)

	renderedOps := make([]entity.SchemaOperation, 0, len(plan.Operations))
	for _, op := range plan.Operations {
		sqlStatements, err := renderSchemaOperation(dialect, liveByName, liveEnumsByName, draftByName, draftEnumsByName, op)
		if err != nil {
			return entity.SchemaChangePlan{}, err
		}
		op.ForwardSQL = append([]string(nil), sqlStatements...)
		plan.ForwardSQL = append(plan.ForwardSQL, sqlStatements...)
		renderedOps = append(renderedOps, op)
	}

	plan.Operations = renderedOps
	rollbackSQL, err := renderRollbackSQL(dialect, liveByName, liveEnumsByName, draftByName, draftEnumsByName, renderedOps)
	if err != nil {
		return entity.SchemaChangePlan{}, err
	}
	plan.RollbackSQL = rollbackSQL
	return plan, nil
}

func renderRollbackSQL(
	dialect schemaDialect,
	liveByName map[string]entity.TableInfo,
	liveEnumsByName map[string]entity.EnumInfo,
	draftByName map[string]entity.TargetTableDraft,
	draftEnumsByName map[string]entity.EnumInfo,
	ops []entity.SchemaOperation,
) ([]string, error) {
	var phase1 []string
	var phase2 []string
	var phase3 []string
	var phase4 []string

	for _, op := range ops {
		switch op.Type {
		case "replace_primary_key":
			draftTable, ok := draftByName[op.Table]
			if !ok {
				return nil, fmt.Errorf("rollback replace primary key %s: draft table not found", op.Table)
			}
			phase1 = append(phase1, renderDropCurrentPrimaryKey(dialect, draftTable)...)
			if liveTable, ok := liveByName[op.LiveTable]; ok {
				phase3 = append(phase3, renderRestorePrimaryKey(dialect, liveTable)...)
			}
		case "add_unique_constraint", "replace_unique_constraint":
			phase1 = append(phase1, renderDropUnique(dialect, op.Table, op.ConstraintName))
			if op.Type == "replace_unique_constraint" {
				liveTable, ok := liveByName[op.LiveTable]
				if !ok {
					return nil, fmt.Errorf("rollback replace unique %s: live table not found", op.LiveTable)
				}
				liveUC, err := mustFindLiveUnique(liveTable, op.LiveConstraintName)
				if err != nil {
					return nil, err
				}
				phase3 = append(phase3, renderAddUnique(dialect, liveTable.Name, entity.TargetUniqueConstraintDraft{
					Name:    liveUC.ConstraintName,
					Columns: append([]string(nil), liveUC.Columns...),
				}))
			}
		case "add_foreign_key", "replace_foreign_key":
			phase1 = append(phase1, renderDropForeignKey(dialect, op.Table, op.ConstraintName))
			if op.Type == "replace_foreign_key" {
				liveTable, ok := liveByName[op.LiveTable]
				if !ok {
					return nil, fmt.Errorf("rollback replace foreign key %s: live table not found", op.LiveTable)
				}
				liveFK, err := mustFindLiveForeignKey(liveTable, op.LiveConstraintName)
				if err != nil {
					return nil, err
				}
				phase3 = append(phase3, renderAddForeignKey(dialect, liveTable.Name, entity.TargetFKDraft{
					Name:              liveFK.ConstraintName,
					Columns:           liveFK.LocalColumns(),
					ColumnName:        firstOrEmpty(liveFK.LocalColumns()),
					ReferencedTable:   liveFK.ReferencedTable,
					ReferencedColumns: liveFK.RemoteColumns(),
					ReferencedColumn:  firstOrEmpty(liveFK.RemoteColumns()),
				}))
			}
		case "create_enum":
			if dialect.driver == "postgres" {
				phase4 = append(phase4, renderDropEnum(dialect, op.EnumName))
			}
		}
	}

	for i := len(ops) - 1; i >= 0; i-- {
		op := ops[i]
		switch op.Type {
		case "rename_table":
			phase2 = append(phase2, renderRenameTable(dialect, op.Table, op.LiveTable))
		case "create_table":
			phase2 = append(phase2, fmt.Sprintf("DROP TABLE %s", dialect.quote(op.Table)))
		case "rename_column":
			phase2 = append(phase2, renderRenameColumn(dialect, op.Table, op.Column, op.LiveColumn))
		case "add_column":
			phase2 = append(phase2, fmt.Sprintf("ALTER TABLE %s DROP COLUMN %s", dialect.quote(op.Table), dialect.quote(op.Column)))
		case "alter_column":
			liveTable, liveCol, draftTable, draftCol, err := mustFindColumnPair(liveByName, draftByName, op)
			if err != nil {
				return nil, err
			}
			phase2 = append(phase2, renderRollbackAlterColumn(dialect, liveTable, liveCol, draftTable, draftCol, liveEnumsByName, draftEnumsByName)...)
		}
	}

	return append(append(append(phase1, phase2...), phase3...), phase4...), nil
}

func renderSchemaOperation(
	dialect schemaDialect,
	liveByName map[string]entity.TableInfo,
	liveEnumsByName map[string]entity.EnumInfo,
	draftByName map[string]entity.TargetTableDraft,
	draftEnumsByName map[string]entity.EnumInfo,
	op entity.SchemaOperation,
) ([]string, error) {
	switch op.Type {
	case "create_enum":
		enumInfo, ok := draftEnumsByName[op.EnumName]
		if !ok {
			return nil, fmt.Errorf("render create enum %s: draft enum not found", op.EnumName)
		}
		return []string{renderCreateEnum(dialect, enumInfo)}, nil
	case "rename_table":
		return []string{renderRenameTable(dialect, op.LiveTable, op.Table)}, nil
	case "create_table":
		table, ok := draftByName[op.Table]
		if !ok {
			return nil, fmt.Errorf("render create table %s: draft table not found", op.Table)
		}
		return []string{renderCreateTable(dialect, table, draftEnumsByName)}, nil
	case "rename_column":
		return []string{renderRenameColumn(dialect, op.Table, op.LiveColumn, op.Column)}, nil
	case "add_column":
		table, col, err := mustFindDraftColumn(draftByName, op.Table, op.Column)
		if err != nil {
			return nil, err
		}
		return []string{fmt.Sprintf("ALTER TABLE %s ADD COLUMN %s", dialect.quote(table.Name), renderColumnDefinition(dialect, col, draftEnumsByName))}, nil
	case "alter_column":
		liveTable, liveCol, draftTable, draftCol, err := mustFindColumnPair(liveByName, draftByName, op)
		if err != nil {
			return nil, err
		}
		return renderAlterColumn(dialect, liveTable, liveCol, draftTable, draftCol, liveEnumsByName, draftEnumsByName), nil
	case "replace_primary_key":
		liveTable, ok := liveByName[op.LiveTable]
		if !ok {
			return nil, fmt.Errorf("render replace primary key %s: live table not found", op.LiveTable)
		}
		draftTable, ok := draftByName[op.Table]
		if !ok {
			return nil, fmt.Errorf("render replace primary key %s: draft table not found", op.Table)
		}
		return renderReplacePrimaryKey(dialect, liveTable, draftTable), nil
	case "add_unique_constraint":
		table, uc, err := mustFindDraftUnique(draftByName, op.Table, op.ConstraintName)
		if err != nil {
			return nil, err
		}
		return []string{renderAddUnique(dialect, table.Name, uc)}, nil
	case "replace_unique_constraint":
		table, uc, err := mustFindDraftUnique(draftByName, op.Table, op.ConstraintName)
		if err != nil {
			return nil, err
		}
		return renderReplaceUnique(dialect, table.Name, op.LiveConstraintName, uc), nil
	case "add_foreign_key":
		table, fk, err := mustFindDraftForeignKey(draftByName, op.Table, op.ConstraintName)
		if err != nil {
			return nil, err
		}
		return []string{renderAddForeignKey(dialect, table.Name, fk)}, nil
	case "replace_foreign_key":
		table, fk, err := mustFindDraftForeignKey(draftByName, op.Table, op.ConstraintName)
		if err != nil {
			return nil, err
		}
		return renderReplaceForeignKey(dialect, table.Name, op.LiveConstraintName, fk), nil
	default:
		return nil, fmt.Errorf("unsupported schema operation %q", op.Type)
	}
}

func renderRenameTable(dialect schemaDialect, liveName, newName string) string {
	if dialect.driver == "mysql" {
		return fmt.Sprintf("RENAME TABLE %s TO %s", dialect.quote(liveName), dialect.quote(newName))
	}
	return fmt.Sprintf("ALTER TABLE %s RENAME TO %s", dialect.quote(liveName), dialect.quote(newName))
}

func renderRenameColumn(dialect schemaDialect, tableName, liveColumn, newColumn string) string {
	return fmt.Sprintf("ALTER TABLE %s RENAME COLUMN %s TO %s",
		dialect.quote(tableName), dialect.quote(liveColumn), dialect.quote(newColumn))
}

func renderCreateEnum(dialect schemaDialect, enumInfo entity.EnumInfo) string {
	labels := make([]string, 0, len(enumInfo.Labels))
	for _, label := range enumInfo.Labels {
		labels = append(labels, renderEnumLiteral(label))
	}
	return fmt.Sprintf("CREATE TYPE %s AS ENUM (%s)", dialect.quote(enumInfo.Name), strings.Join(labels, ", "))
}

func renderDropEnum(dialect schemaDialect, enumName string) string {
	return fmt.Sprintf("DROP TYPE %s", dialect.quote(enumName))
}

func renderCreateTable(dialect schemaDialect, table entity.TargetTableDraft, enumsByName map[string]entity.EnumInfo) string {
	defs := make([]string, 0, len(table.Columns)+len(table.UniqueConstraints)+1)
	for _, col := range table.Columns {
		defs = append(defs, renderColumnDefinition(dialect, col, enumsByName))
	}
	if len(table.PrimaryKey) > 0 {
		if dialect.driver == "postgres" && table.PrimaryKeyName != "" {
			defs = append(defs, fmt.Sprintf("CONSTRAINT %s PRIMARY KEY (%s)",
				dialect.quote(table.PrimaryKeyName), quoteJoined(dialect, table.PrimaryKey)))
		} else {
			defs = append(defs, fmt.Sprintf("PRIMARY KEY (%s)", quoteJoined(dialect, table.PrimaryKey)))
		}
	}
	for _, uc := range table.UniqueConstraints {
		defs = append(defs, fmt.Sprintf("CONSTRAINT %s UNIQUE (%s)",
			dialect.quote(uc.Name), quoteJoined(dialect, uc.Columns)))
	}

	return fmt.Sprintf("CREATE TABLE %s (%s)", dialect.quote(table.Name), strings.Join(defs, ", "))
}

func renderColumnDefinition(dialect schemaDialect, col entity.TargetColumnDraft, enumsByName map[string]entity.EnumInfo) string {
	definition := []string{dialect.quote(col.Name), renderColumnType(dialect, col, enumsByName)}
	if col.DefaultValue != nil && !(dialect.driver == "mysql" && col.AutoIncrement) {
		definition = append(definition, "DEFAULT "+renderDefaultValue(col.DataType, *col.DefaultValue))
	}
	if col.IsNullable {
		if dialect.driver == "mysql" {
			definition = append(definition, "NULL")
		}
	} else {
		definition = append(definition, "NOT NULL")
	}
	if dialect.driver == "mysql" && col.AutoIncrement {
		definition = append(definition, "AUTO_INCREMENT")
	}
	return strings.Join(definition, " ")
}

func renderColumnType(dialect schemaDialect, col entity.TargetColumnDraft, enumsByName map[string]entity.EnumInfo) string {
	if strings.EqualFold(strings.TrimSpace(col.DataType), "enum") || strings.TrimSpace(col.EnumType) != "" {
		if dialect.driver == "postgres" {
			return dialect.quote(col.EnumType)
		}
		enumInfo, ok := enumsByName[col.EnumType]
		if !ok {
			return "enum"
		}
		return renderMySQLEnumType(enumInfo.Labels)
	}
	return col.DataType
}

func renderLiveColumnType(dialect schemaDialect, col entity.ColumnInfo, enumsByName map[string]entity.EnumInfo) string {
	if strings.EqualFold(strings.TrimSpace(col.DataType), "enum") || strings.TrimSpace(col.EnumType) != "" {
		if dialect.driver == "postgres" {
			return dialect.quote(col.EnumType)
		}
		enumInfo, ok := enumsByName[col.EnumType]
		if !ok {
			return "enum"
		}
		return renderMySQLEnumType(enumInfo.Labels)
	}
	return col.DataType
}

func renderAlterColumn(
	dialect schemaDialect,
	_ entity.TableInfo,
	liveCol entity.ColumnInfo,
	draftTable entity.TargetTableDraft,
	draftCol entity.TargetColumnDraft,
	liveEnumsByName map[string]entity.EnumInfo,
	draftEnumsByName map[string]entity.EnumInfo,
) []string {
	if dialect.driver == "mysql" {
		return []string{
			fmt.Sprintf("ALTER TABLE %s MODIFY COLUMN %s", dialect.quote(draftTable.Name), renderColumnDefinition(dialect, draftCol, draftEnumsByName)),
		}
	}

	var statements []string
	columnName := dialect.quote(draftCol.Name)
	tableName := dialect.quote(draftTable.Name)
	liveType := renderLiveColumnType(dialect, liveCol, liveEnumsByName)
	draftType := renderColumnType(dialect, draftCol, draftEnumsByName)

	if !strings.EqualFold(strings.TrimSpace(liveType), strings.TrimSpace(draftType)) {
		statements = append(statements,
			fmt.Sprintf("ALTER TABLE %s ALTER COLUMN %s TYPE %s USING %s::%s",
				tableName, columnName, draftType, columnName, draftType))
	}

	if !equalStringPointerValues(liveCol.DefaultValue, draftCol.DefaultValue) {
		if draftCol.DefaultValue == nil {
			statements = append(statements, fmt.Sprintf("ALTER TABLE %s ALTER COLUMN %s DROP DEFAULT", tableName, columnName))
		} else {
			statements = append(statements, fmt.Sprintf("ALTER TABLE %s ALTER COLUMN %s SET DEFAULT %s",
				tableName, columnName, renderDefaultValue(draftCol.DataType, *draftCol.DefaultValue)))
		}
	}

	if liveCol.IsNullable != draftCol.IsNullable {
		if draftCol.IsNullable {
			statements = append(statements, fmt.Sprintf("ALTER TABLE %s ALTER COLUMN %s DROP NOT NULL", tableName, columnName))
		} else {
			statements = append(statements, fmt.Sprintf("ALTER TABLE %s ALTER COLUMN %s SET NOT NULL", tableName, columnName))
		}
	}

	return statements
}

func renderRollbackAlterColumn(
	dialect schemaDialect,
	_ entity.TableInfo,
	liveCol entity.ColumnInfo,
	draftTable entity.TargetTableDraft,
	draftCol entity.TargetColumnDraft,
	liveEnumsByName map[string]entity.EnumInfo,
	_ map[string]entity.EnumInfo,
) []string {
	restore := entity.TargetColumnDraft{
		Name:         draftCol.Name,
		DataType:     liveCol.DataType,
		EnumType:     liveCol.EnumType,
		IsNullable:   liveCol.IsNullable,
		DefaultValue: liveCol.DefaultValue,
		OrdinalPos:   draftCol.OrdinalPos,
	}

	if dialect.driver == "mysql" {
		return []string{
			fmt.Sprintf("ALTER TABLE %s MODIFY COLUMN %s", dialect.quote(draftTable.Name), renderColumnDefinition(dialect, restore, liveEnumsByName)),
		}
	}

	var statements []string
	columnName := dialect.quote(draftCol.Name)
	tableName := dialect.quote(draftTable.Name)
	liveType := renderColumnType(dialect, restore, liveEnumsByName)
	draftType := renderLiveColumnType(dialect, entity.ColumnInfo{
		DataType: draftCol.DataType,
		EnumType: draftCol.EnumType,
	}, liveEnumsByName)

	if !strings.EqualFold(strings.TrimSpace(liveType), strings.TrimSpace(draftType)) {
		statements = append(statements,
			fmt.Sprintf("ALTER TABLE %s ALTER COLUMN %s TYPE %s USING %s::%s",
				tableName, columnName, liveType, columnName, liveType))
	}

	if !equalStringPointerValues(liveCol.DefaultValue, draftCol.DefaultValue) {
		if liveCol.DefaultValue == nil {
			statements = append(statements, fmt.Sprintf("ALTER TABLE %s ALTER COLUMN %s DROP DEFAULT", tableName, columnName))
		} else {
			statements = append(statements, fmt.Sprintf("ALTER TABLE %s ALTER COLUMN %s SET DEFAULT %s",
				tableName, columnName, renderDefaultValue(liveCol.DataType, *liveCol.DefaultValue)))
		}
	}

	if liveCol.IsNullable != draftCol.IsNullable {
		if liveCol.IsNullable {
			statements = append(statements, fmt.Sprintf("ALTER TABLE %s ALTER COLUMN %s DROP NOT NULL", tableName, columnName))
		} else {
			statements = append(statements, fmt.Sprintf("ALTER TABLE %s ALTER COLUMN %s SET NOT NULL", tableName, columnName))
		}
	}

	return statements
}

func renderReplacePrimaryKey(dialect schemaDialect, liveTable entity.TableInfo, draftTable entity.TargetTableDraft) []string {
	var statements []string
	tableName := dialect.quote(draftTable.Name)

	if len(liveTable.PrimaryKey) > 0 {
		if dialect.driver == "mysql" {
			statements = append(statements, fmt.Sprintf("ALTER TABLE %s DROP PRIMARY KEY", tableName))
		} else if liveTable.PrimaryKeyName != "" {
			statements = append(statements, fmt.Sprintf("ALTER TABLE %s DROP CONSTRAINT %s", tableName, dialect.quote(liveTable.PrimaryKeyName)))
		}
	}

	if len(draftTable.PrimaryKey) > 0 {
		if dialect.driver == "postgres" && draftTable.PrimaryKeyName != "" {
			statements = append(statements, fmt.Sprintf("ALTER TABLE %s ADD CONSTRAINT %s PRIMARY KEY (%s)",
				tableName, dialect.quote(draftTable.PrimaryKeyName), quoteJoined(dialect, draftTable.PrimaryKey)))
		} else {
			statements = append(statements, fmt.Sprintf("ALTER TABLE %s ADD PRIMARY KEY (%s)",
				tableName, quoteJoined(dialect, draftTable.PrimaryKey)))
		}
	}

	return statements
}

func renderAddUnique(dialect schemaDialect, tableName string, uc entity.TargetUniqueConstraintDraft) string {
	return fmt.Sprintf("ALTER TABLE %s ADD CONSTRAINT %s UNIQUE (%s)",
		dialect.quote(tableName), dialect.quote(uc.Name), quoteJoined(dialect, uc.Columns))
}

func renderDropUnique(dialect schemaDialect, tableName, constraintName string) string {
	if dialect.driver == "mysql" {
		return fmt.Sprintf("ALTER TABLE %s DROP INDEX %s", dialect.quote(tableName), dialect.quote(constraintName))
	}
	return fmt.Sprintf("ALTER TABLE %s DROP CONSTRAINT %s", dialect.quote(tableName), dialect.quote(constraintName))
}

func renderReplaceUnique(dialect schemaDialect, tableName, liveName string, uc entity.TargetUniqueConstraintDraft) []string {
	var statements []string
	if dialect.driver == "mysql" {
		statements = append(statements, fmt.Sprintf("ALTER TABLE %s DROP INDEX %s", dialect.quote(tableName), dialect.quote(liveName)))
	} else {
		statements = append(statements, fmt.Sprintf("ALTER TABLE %s DROP CONSTRAINT %s", dialect.quote(tableName), dialect.quote(liveName)))
	}
	statements = append(statements, renderAddUnique(dialect, tableName, uc))
	return statements
}

func renderAddForeignKey(dialect schemaDialect, tableName string, fk entity.TargetFKDraft) string {
	return fmt.Sprintf("ALTER TABLE %s ADD %s",
		dialect.quote(tableName), renderForeignKeyConstraint(dialect, fk))
}

func renderDropForeignKey(dialect schemaDialect, tableName, constraintName string) string {
	if dialect.driver == "mysql" {
		return fmt.Sprintf("ALTER TABLE %s DROP FOREIGN KEY %s", dialect.quote(tableName), dialect.quote(constraintName))
	}
	return fmt.Sprintf("ALTER TABLE %s DROP CONSTRAINT %s", dialect.quote(tableName), dialect.quote(constraintName))
}

func renderReplaceForeignKey(dialect schemaDialect, tableName, liveName string, fk entity.TargetFKDraft) []string {
	var statements []string
	if dialect.driver == "mysql" {
		statements = append(statements, fmt.Sprintf("ALTER TABLE %s DROP FOREIGN KEY %s", dialect.quote(tableName), dialect.quote(liveName)))
	} else {
		statements = append(statements, fmt.Sprintf("ALTER TABLE %s DROP CONSTRAINT %s", dialect.quote(tableName), dialect.quote(liveName)))
	}
	statements = append(statements, renderAddForeignKey(dialect, tableName, fk))
	return statements
}

func renderForeignKeyConstraint(dialect schemaDialect, fk entity.TargetFKDraft) string {
	localColumns := fk.LocalColumns()
	remoteColumns := fk.RemoteColumns()
	return fmt.Sprintf("CONSTRAINT %s FOREIGN KEY (%s) REFERENCES %s (%s)",
		dialect.quote(fk.Name),
		quoteJoined(dialect, localColumns),
		dialect.quote(fk.ReferencedTable),
		quoteJoined(dialect, remoteColumns))
}

func quoteJoined(dialect schemaDialect, columns []string) string {
	quoted := make([]string, len(columns))
	for i, col := range columns {
		quoted[i] = dialect.quote(col)
	}
	return strings.Join(quoted, ", ")
}

func firstOrEmpty(values []string) string {
	if len(values) == 0 {
		return ""
	}
	return values[0]
}

func mapEnumInfoByName(enums []entity.EnumInfo) map[string]entity.EnumInfo {
	byName := make(map[string]entity.EnumInfo, len(enums))
	for _, enumInfo := range enums {
		byName[enumInfo.Name] = enumInfo
	}
	return byName
}

func quoteMySQL(ident string) string {
	return "`" + ident + "`"
}

func quotePostgres(ident string) string {
	return `"` + ident + `"`
}

func renderDefaultValue(dataType, value string) string {
	trimmed := strings.TrimSpace(value)
	if rule.NormalizeType(dataType) == "bool" {
		if normalized, ok := rule.NormalizeBooleanDefaultLiteral(trimmed); ok {
			return normalized
		}
	}
	lower := strings.ToLower(trimmed)
	switch {
	case trimmed == "":
		return "''"
	case strings.HasPrefix(trimmed, "'") || strings.HasPrefix(trimmed, "\""):
		return trimmed
	case lower == "null" || lower == "current_timestamp" || lower == "current_timestamp()" || lower == "now()" || lower == "true" || lower == "false":
		return trimmed
	case strings.Contains(trimmed, "::"):
		return trimmed
	case strings.Contains(trimmed, "(") && strings.HasSuffix(trimmed, ")"):
		return trimmed
	}

	switch rule.NormalizeType(dataType) {
	case "string", "text", "json", "date", "time":
		return "'" + strings.ReplaceAll(trimmed, "'", "''") + "'"
	default:
		return trimmed
	}
}

func mustFindDraftColumn(
	draftByName map[string]entity.TargetTableDraft,
	tableName, columnName string,
) (entity.TargetTableDraft, entity.TargetColumnDraft, error) {
	table, ok := draftByName[tableName]
	if !ok {
		return entity.TargetTableDraft{}, entity.TargetColumnDraft{}, fmt.Errorf("draft table %s not found", tableName)
	}
	for _, col := range table.Columns {
		if col.Name == columnName {
			return table, col, nil
		}
	}
	return entity.TargetTableDraft{}, entity.TargetColumnDraft{}, fmt.Errorf("draft column %s.%s not found", tableName, columnName)
}

func mustFindColumnPair(
	liveByName map[string]entity.TableInfo,
	draftByName map[string]entity.TargetTableDraft,
	op entity.SchemaOperation,
) (entity.TableInfo, entity.ColumnInfo, entity.TargetTableDraft, entity.TargetColumnDraft, error) {
	liveTable, ok := liveByName[op.LiveTable]
	if !ok {
		return entity.TableInfo{}, entity.ColumnInfo{}, entity.TargetTableDraft{}, entity.TargetColumnDraft{}, fmt.Errorf("live table %s not found", op.LiveTable)
	}
	draftTable, draftCol, err := mustFindDraftColumn(draftByName, op.Table, op.Column)
	if err != nil {
		return entity.TableInfo{}, entity.ColumnInfo{}, entity.TargetTableDraft{}, entity.TargetColumnDraft{}, err
	}
	for _, col := range liveTable.Columns {
		if col.Name == op.LiveColumn {
			return liveTable, col, draftTable, draftCol, nil
		}
	}
	return entity.TableInfo{}, entity.ColumnInfo{}, entity.TargetTableDraft{}, entity.TargetColumnDraft{}, fmt.Errorf("live column %s.%s not found", op.LiveTable, op.LiveColumn)
}

func mustFindDraftUnique(
	draftByName map[string]entity.TargetTableDraft,
	tableName, constraintName string,
) (entity.TargetTableDraft, entity.TargetUniqueConstraintDraft, error) {
	table, ok := draftByName[tableName]
	if !ok {
		return entity.TargetTableDraft{}, entity.TargetUniqueConstraintDraft{}, fmt.Errorf("draft table %s not found", tableName)
	}
	for _, uc := range table.UniqueConstraints {
		if uc.Name == constraintName {
			return table, uc, nil
		}
	}
	return entity.TargetTableDraft{}, entity.TargetUniqueConstraintDraft{}, fmt.Errorf("draft unique constraint %s on %s not found", constraintName, tableName)
}

func mustFindDraftForeignKey(
	draftByName map[string]entity.TargetTableDraft,
	tableName, constraintName string,
) (entity.TargetTableDraft, entity.TargetFKDraft, error) {
	table, ok := draftByName[tableName]
	if !ok {
		return entity.TargetTableDraft{}, entity.TargetFKDraft{}, fmt.Errorf("draft table %s not found", tableName)
	}
	for _, fk := range table.ForeignKeys {
		if fk.Name == constraintName {
			return table, fk, nil
		}
	}
	return entity.TargetTableDraft{}, entity.TargetFKDraft{}, fmt.Errorf("draft foreign key %s on %s not found", constraintName, tableName)
}

func synthesizedPseudoForeignKeys(
	table entity.TargetTableDraft,
	allTables []entity.TargetTableDraft,
) []entity.TargetFKDraft {
	if len(table.PseudoForeignKeys) == 0 {
		return nil
	}

	pkByTable := make(map[string][]string, len(allTables))
	for _, candidate := range allTables {
		if len(candidate.PrimaryKey) == 0 {
			continue
		}
		pkByTable[candidate.Name] = append([]string(nil), candidate.PrimaryKey...)
	}

	var foreignKeys []entity.TargetFKDraft
	for _, pseudo := range table.PseudoForeignKeys {
		if !pseudo.CreateRealConstraint {
			continue
		}
		referencedPK := pkByTable[pseudo.ReferencedTable]
		if len(referencedPK) == 0 {
			continue
		}
		foreignKeys = append(foreignKeys, entity.TargetFKDraft{
			Name:              pseudo.Name,
			Columns:           append([]string(nil), pseudo.Columns...),
			ColumnName:        firstOrEmpty(pseudo.Columns),
			ReferencedTable:   pseudo.ReferencedTable,
			ReferencedColumns: append([]string(nil), referencedPK...),
			ReferencedColumn:  firstOrEmpty(referencedPK),
		})
	}
	return foreignKeys
}

func execSchemaSQL(ctx context.Context, exec dbExecer, statements []string) error {
	for _, statement := range statements {
		if strings.TrimSpace(statement) == "" {
			continue
		}
		if _, err := exec.ExecContext(ctx, statement); err != nil {
			return fmt.Errorf("exec schema sql %q: %w", statement, err)
		}
	}
	return nil
}

func renderDropCurrentPrimaryKey(dialect schemaDialect, table entity.TargetTableDraft) []string {
	if len(table.PrimaryKey) == 0 {
		return nil
	}
	if dialect.driver == "mysql" {
		return []string{fmt.Sprintf("ALTER TABLE %s DROP PRIMARY KEY", dialect.quote(table.Name))}
	}
	if table.PrimaryKeyName == "" {
		return nil
	}
	return []string{fmt.Sprintf("ALTER TABLE %s DROP CONSTRAINT %s", dialect.quote(table.Name), dialect.quote(table.PrimaryKeyName))}
}

func renderRestorePrimaryKey(dialect schemaDialect, table entity.TableInfo) []string {
	if len(table.PrimaryKey) == 0 {
		return nil
	}
	if dialect.driver == "postgres" && table.PrimaryKeyName != "" {
		return []string{
			fmt.Sprintf("ALTER TABLE %s ADD CONSTRAINT %s PRIMARY KEY (%s)",
				dialect.quote(table.Name), dialect.quote(table.PrimaryKeyName), quoteJoined(dialect, table.PrimaryKey)),
		}
	}
	return []string{
		fmt.Sprintf("ALTER TABLE %s ADD PRIMARY KEY (%s)", dialect.quote(table.Name), quoteJoined(dialect, table.PrimaryKey)),
	}
}

func mustFindLiveUnique(table entity.TableInfo, constraintName string) (entity.UniqueConstraint, error) {
	for _, uc := range table.UniqueConstraints {
		if uc.ConstraintName == constraintName {
			return uc, nil
		}
	}
	return entity.UniqueConstraint{}, fmt.Errorf("live unique constraint %s on %s not found", constraintName, table.Name)
}

func mustFindLiveForeignKey(table entity.TableInfo, constraintName string) (entity.FKInfo, error) {
	for _, fk := range table.ForeignKeys {
		if fk.ConstraintName == constraintName {
			return fk, nil
		}
	}
	return entity.FKInfo{}, fmt.Errorf("live foreign key %s on %s not found", constraintName, table.Name)
}

func equalStringPointerValues(a *string, b *string) bool {
	switch {
	case a == nil && b == nil:
		return true
	case a == nil || b == nil:
		return false
	default:
		return strings.TrimSpace(*a) == strings.TrimSpace(*b)
	}
}
