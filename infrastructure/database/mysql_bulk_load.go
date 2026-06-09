package database

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"db-migrator/domain/entity"
	"db-migrator/domain/port"
)

type mysqlBulkLoadSession struct {
	tx             *sql.Tx
	ownsTx         bool
	dbName         string
	spec           entity.BulkLoadSpec
	rawTable       string
	generatedTable string
	stagedRows     int64
	closed         bool
}

func (a *MySQLAdapter) BeginBulkLoad(ctx context.Context, spec entity.BulkLoadSpec) (port.BulkLoadSession, error) {
	tx := a.tx
	ownsTx := false
	if tx == nil {
		var err error
		tx, err = a.db.BeginTx(ctx, nil)
		if err != nil {
			return nil, fmt.Errorf("begin bulk-load transaction: %w", err)
		}
		ownsTx = true
	}

	session := &mysqlBulkLoadSession{
		tx:         tx,
		ownsTx:     ownsTx,
		dbName:     a.dbName,
		spec:       spec,
		rawTable:   newTempTableName("bulk_raw"),
		stagedRows: 0,
	}
	if spec.PKGenerationMode == entity.BulkLoadPKGenerationDatabaseDefault {
		session.generatedTable = newTempTableName("bulk_generated")
	}

	if err := session.init(ctx); err != nil {
		if ownsTx {
			_ = tx.Rollback()
		}
		return nil, err
	}
	return session, nil
}

func (s *mysqlBulkLoadSession) init(ctx context.Context) error {
	if err := s.createRawStageTable(ctx); err != nil {
		return err
	}
	if s.generatedTable != "" {
		if err := s.createGeneratedStageTable(ctx); err != nil {
			return err
		}
	}
	return nil
}

func (s *mysqlBulkLoadSession) StageRows(ctx context.Context, rows []entity.StagedRow) error {
	if len(rows) == 0 {
		return nil
	}

	columns := append([]string{bulkStageIDColumn, bulkOriginPKTokenColumn}, s.spec.TargetColumns...)
	query := buildMySQLStageInsert(s.rawTable, columns, len(rows))
	args := make([]interface{}, 0, len(rows)*(len(columns)))
	for _, row := range rows {
		args = append(args, row.StageID, nullableToken(row.OriginPKToken))
		args = append(args, row.Values...)
	}

	if _, err := s.tx.ExecContext(ctx, query, args...); err != nil {
		return fmt.Errorf("stage rows into %s: %w", s.rawTable, err)
	}
	s.stagedRows += int64(len(rows))
	return nil
}

func (s *mysqlBulkLoadSession) Commit(ctx context.Context) (entity.BulkLoadResult, error) {
	if s.closed {
		return entity.BulkLoadResult{}, fmt.Errorf("bulk-load session already closed")
	}

	result := entity.BulkLoadResult{}
	if s.generatedTable != "" {
		if err := s.populateGeneratedStage(ctx); err != nil {
			return result, err
		}
	}

	insertedRows, err := s.mergeIntoTarget(ctx)
	if err != nil {
		return result, err
	}
	result.InsertedRows = insertedRows
	if s.spec.SkipDuplicates {
		result.SkippedRows = s.stagedRows - insertedRows
	}

	if err := s.reseedTargetAutoIncrement(ctx); err != nil {
		return result, err
	}

	mappings, err := s.resolveMappings(ctx)
	if err != nil {
		return result, err
	}
	result.IDMappings = mappings

	if err := s.dropTempTables(ctx); err != nil {
		return result, err
	}

	if s.ownsTx {
		if err := s.tx.Commit(); err != nil {
			return result, fmt.Errorf("commit mysql bulk load: %w", err)
		}
	}
	s.closed = true
	return result, nil
}

func (s *mysqlBulkLoadSession) Abort(ctx context.Context) error {
	if s.closed {
		return nil
	}
	defer func() { s.closed = true }()

	if s.ownsTx {
		return s.tx.Rollback()
	}
	return s.dropTempTables(ctx)
}

func (s *mysqlBulkLoadSession) createRawStageTable(ctx context.Context) error {
	defs := []string{
		fmt.Sprintf("%s BIGINT NOT NULL", myIdent(bulkStageIDColumn)),
		fmt.Sprintf("%s TEXT NULL", myIdent(bulkOriginPKTokenColumn)),
	}
	for _, columnName := range s.spec.TargetColumns {
		column, ok := findTableColumn(s.spec.TargetTableInfo, columnName)
		if !ok {
			return fmt.Errorf("target column metadata missing for %s.%s", s.spec.TargetTable, columnName)
		}
		defs = append(defs, fmt.Sprintf("%s %s NULL", myIdent(column.Name), column.DataType))
	}

	query := fmt.Sprintf("CREATE TEMPORARY TABLE %s (%s)", myIdent(s.rawTable), strings.Join(defs, ", "))
	if _, err := s.tx.ExecContext(ctx, query); err != nil {
		return fmt.Errorf("create raw temp table %s: %w", s.rawTable, err)
	}
	return nil
}

func (s *mysqlBulkLoadSession) createGeneratedStageTable(ctx context.Context) error {
	defs := []string{
		fmt.Sprintf("%s BIGINT NOT NULL", myIdent(bulkStageIDColumn)),
		fmt.Sprintf("%s TEXT NULL", myIdent(bulkOriginPKTokenColumn)),
	}

	for _, columnName := range s.spec.TargetColumns {
		column, ok := findTableColumn(s.spec.TargetTableInfo, columnName)
		if !ok {
			return fmt.Errorf("target column metadata missing for %s.%s", s.spec.TargetTable, columnName)
		}
		defs = append(defs, fmt.Sprintf("%s %s NULL", myIdent(column.Name), column.DataType))
	}

	pkColumn, ok := findTableColumn(s.spec.TargetTableInfo, s.spec.TargetPKColumn)
	if !ok {
		return fmt.Errorf("target PK metadata missing for %s.%s", s.spec.TargetTable, s.spec.TargetPKColumn)
	}

	pkDef, err := s.generatedPKDefinition(pkColumn)
	if err != nil {
		return err
	}
	defs = append(defs, pkDef)

	query := fmt.Sprintf("CREATE TEMPORARY TABLE %s (%s)", myIdent(s.generatedTable), strings.Join(defs, ", "))
	if _, err := s.tx.ExecContext(ctx, query); err != nil {
		return fmt.Errorf("create generated temp table %s: %w", s.generatedTable, err)
	}

	if pkColumn.IsAutoIncrement {
		nextValue, err := s.targetNextAutoIncrement(ctx)
		if err != nil {
			return err
		}
		alter := fmt.Sprintf("ALTER TABLE %s AUTO_INCREMENT = %d", myIdent(s.generatedTable), nextValue)
		if _, err := s.tx.ExecContext(ctx, alter); err != nil {
			return fmt.Errorf("seed generated temp table %s auto_increment: %w", s.generatedTable, err)
		}
	}
	return nil
}

func (s *mysqlBulkLoadSession) generatedPKDefinition(column entity.ColumnInfo) (string, error) {
	switch {
	case column.IsAutoIncrement:
		return fmt.Sprintf("%s %s NOT NULL AUTO_INCREMENT", myIdent(column.Name), column.DataType), nil
	case column.DefaultValue != nil && strings.TrimSpace(*column.DefaultValue) != "":
		return fmt.Sprintf("%s %s NOT NULL DEFAULT %s", myIdent(column.Name), column.DataType, *column.DefaultValue), nil
	default:
		return "", fmt.Errorf("database-default PK generation is not defined for %s.%s", s.spec.TargetTable, column.Name)
	}
}

func (s *mysqlBulkLoadSession) populateGeneratedStage(ctx context.Context) error {
	query := buildMySQLPopulateGeneratedQuery(s.rawTable, s.generatedTable, s.spec.TargetColumns)
	if _, err := s.tx.ExecContext(ctx, query); err != nil {
		return fmt.Errorf("populate generated temp table %s: %w", s.generatedTable, err)
	}
	return nil
}

func (s *mysqlBulkLoadSession) mergeIntoTarget(ctx context.Context) (int64, error) {
	query := buildMySQLMergeQuery(s.spec, s.sourceTable())
	result, err := s.tx.ExecContext(ctx, query)
	if err != nil {
		return 0, fmt.Errorf("merge staged rows into %s: %w", s.spec.TargetTable, err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("read inserted row count for %s: %w", s.spec.TargetTable, err)
	}
	return affected, nil
}

func (s *mysqlBulkLoadSession) reseedTargetAutoIncrement(ctx context.Context) error {
	if s.generatedTable == "" || s.spec.TargetPKColumn == "" {
		return nil
	}
	pkColumn, ok := findTableColumn(s.spec.TargetTableInfo, s.spec.TargetPKColumn)
	if !ok || !pkColumn.IsAutoIncrement {
		return nil
	}

	query := buildMySQLInsertedPKMaxQuery(s.spec, s.sourceTable())
	var maxInserted sql.NullInt64
	if err := s.tx.QueryRowContext(ctx, query).Scan(&maxInserted); err != nil {
		return fmt.Errorf("read max inserted PK for %s: %w", s.spec.TargetTable, err)
	}
	if !maxInserted.Valid {
		return nil
	}

	alter := buildMySQLReseedQuery(s.spec.TargetTable, maxInserted.Int64+1)
	if _, err := s.tx.ExecContext(ctx, alter); err != nil {
		return fmt.Errorf("reseed target auto_increment for %s: %w", s.spec.TargetTable, err)
	}
	return nil
}

func (s *mysqlBulkLoadSession) resolveMappings(ctx context.Context) ([]entity.BulkLoadResolvedID, error) {
	if !s.spec.NeedsNewPK {
		return s.resolveExistingPKMappings(ctx)
	}
	if s.spec.TargetPKColumn == "" {
		return nil, nil
	}
	if s.spec.ReconcileConstraint != nil {
		return s.resolveReconciledMappings(ctx)
	}
	return s.resolveSourcePKMappings(ctx)
}

func (s *mysqlBulkLoadSession) resolveExistingPKMappings(ctx context.Context) ([]entity.BulkLoadResolvedID, error) {
	pkColumns := s.spec.TargetTableInfo.PrimaryKey
	if len(pkColumns) == 0 {
		return nil, nil
	}
	query := buildMySQLExistingPKMappingQuery(s.rawTable, pkColumns)
	rows, err := s.tx.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("resolve staged PK mappings for %s: %w", s.spec.TargetTable, err)
	}
	defer rows.Close()
	return scanResolvedMappings(rows, len(pkColumns))
}

func (s *mysqlBulkLoadSession) resolveSourcePKMappings(ctx context.Context) ([]entity.BulkLoadResolvedID, error) {
	query := buildMySQLSourcePKMappingQuery(s.sourceTable(), s.spec.TargetPKColumn)
	rows, err := s.tx.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("resolve staged generated PK mappings for %s: %w", s.spec.TargetTable, err)
	}
	defer rows.Close()
	return scanResolvedMappings(rows, 1)
}

func (s *mysqlBulkLoadSession) resolveReconciledMappings(ctx context.Context) ([]entity.BulkLoadResolvedID, error) {
	query := buildMySQLReconcileQuery(s.spec, s.sourceTable())
	rows, err := s.tx.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("reconcile staged PK mappings for %s: %w", s.spec.TargetTable, err)
	}
	defer rows.Close()
	return scanResolvedMappings(rows, 1)
}

func (s *mysqlBulkLoadSession) targetNextAutoIncrement(ctx context.Context) (int64, error) {
	var nextValue sql.NullInt64
	query := `
		SELECT AUTO_INCREMENT
		FROM information_schema.TABLES
		WHERE TABLE_SCHEMA = ? AND TABLE_NAME = ?
	`
	if err := s.tx.QueryRowContext(ctx, query, s.dbName, s.spec.TargetTable).Scan(&nextValue); err != nil {
		return 0, fmt.Errorf("read auto_increment for %s: %w", s.spec.TargetTable, err)
	}
	if !nextValue.Valid || nextValue.Int64 < 1 {
		return 1, nil
	}
	return nextValue.Int64, nil
}

func (s *mysqlBulkLoadSession) dropTempTables(ctx context.Context) error {
	tables := []string{s.rawTable}
	if s.generatedTable != "" {
		tables = append(tables, s.generatedTable)
	}
	for _, tableName := range tables {
		query := fmt.Sprintf("DROP TEMPORARY TABLE IF EXISTS %s", myIdent(tableName))
		if _, err := s.tx.ExecContext(ctx, query); err != nil {
			return fmt.Errorf("drop temp table %s: %w", tableName, err)
		}
	}
	return nil
}

func (s *mysqlBulkLoadSession) sourceTable() string {
	if s.generatedTable != "" {
		return s.generatedTable
	}
	return s.rawTable
}

func buildMySQLStageInsert(tableName string, columns []string, rowCount int) string {
	var sb strings.Builder
	sb.WriteString("INSERT INTO ")
	sb.WriteString(myIdent(tableName))
	sb.WriteString(" (")
	sb.WriteString(myColumnList(columns))
	sb.WriteString(") VALUES ")

	placeholder := "(" + strings.TrimSuffix(strings.Repeat("?,", len(columns)), ",") + ")"
	for i := 0; i < rowCount; i++ {
		if i > 0 {
			sb.WriteString(", ")
		}
		sb.WriteString(placeholder)
	}
	return sb.String()
}

func myIdent(identifier string) string {
	return "`" + identifier + "`"
}

func myColumnList(columns []string) string {
	quoted := make([]string, len(columns))
	for i, column := range columns {
		quoted[i] = myIdent(column)
	}
	return strings.Join(quoted, ", ")
}

func buildMySQLPopulateGeneratedQuery(rawTable, generatedTable string, columns []string) string {
	allColumns := append([]string{bulkStageIDColumn, bulkOriginPKTokenColumn}, columns...)
	columnList := myColumnList(allColumns)
	return fmt.Sprintf(
		"INSERT INTO %s (%s) SELECT %s FROM %s ORDER BY %s",
		myIdent(generatedTable),
		columnList,
		columnList,
		myIdent(rawTable),
		myIdent(bulkStageIDColumn),
	)
}

func buildMySQLMergeQuery(spec entity.BulkLoadSpec, sourceTable string) string {
	columns := mergeColumnsForSpec(spec)
	prefix := "INSERT INTO "
	if spec.SkipDuplicates {
		prefix = "INSERT IGNORE INTO "
	}
	return prefix + fmt.Sprintf(
		"%s (%s) SELECT %s FROM %s ORDER BY %s",
		myIdent(spec.TargetTable),
		myColumnList(columns),
		myColumnList(columns),
		myIdent(sourceTable),
		myIdent(bulkStageIDColumn),
	)
}

func buildMySQLInsertedPKMaxQuery(spec entity.BulkLoadSpec, sourceTable string) string {
	return fmt.Sprintf(
		"SELECT MAX(s.%s) FROM %s s JOIN %s t ON t.%s = s.%s",
		myIdent(spec.TargetPKColumn),
		myIdent(sourceTable),
		myIdent(spec.TargetTable),
		myIdent(spec.TargetPKColumn),
		myIdent(spec.TargetPKColumn),
	)
}

func buildMySQLReseedQuery(targetTable string, nextValue int64) string {
	return fmt.Sprintf("ALTER TABLE %s AUTO_INCREMENT = %d", myIdent(targetTable), nextValue)
}

func buildMySQLExistingPKMappingQuery(stageTable string, pkColumns []string) string {
	return fmt.Sprintf(
		"SELECT %s, %s FROM %s WHERE %s IS NOT NULL AND %s <> '' ORDER BY %s",
		myIdent(bulkOriginPKTokenColumn),
		myColumnList(pkColumns),
		myIdent(stageTable),
		myIdent(bulkOriginPKTokenColumn),
		myIdent(bulkOriginPKTokenColumn),
		myIdent(bulkStageIDColumn),
	)
}

func buildMySQLSourcePKMappingQuery(stageTable, pkColumn string) string {
	return fmt.Sprintf(
		"SELECT %s, %s FROM %s WHERE %s IS NOT NULL AND %s <> '' ORDER BY %s",
		myIdent(bulkOriginPKTokenColumn),
		myIdent(pkColumn),
		myIdent(stageTable),
		myIdent(bulkOriginPKTokenColumn),
		myIdent(bulkOriginPKTokenColumn),
		myIdent(bulkStageIDColumn),
	)
}

func buildMySQLReconcileQuery(spec entity.BulkLoadSpec, sourceTable string) string {
	joinConditions := make([]string, 0, len(spec.ReconcileConstraint.Columns))
	for _, column := range spec.ReconcileConstraint.Columns {
		joinConditions = append(joinConditions, fmt.Sprintf("t.%s <=> s.%s", myIdent(column), myIdent(column)))
	}
	return fmt.Sprintf(
		`SELECT s.%s, t.%s
		 FROM %s s
		 JOIN %s t ON %s
		 WHERE s.%s IS NOT NULL AND s.%s <> ''
		 ORDER BY s.%s`,
		myIdent(bulkOriginPKTokenColumn),
		myIdent(spec.TargetPKColumn),
		myIdent(sourceTable),
		myIdent(spec.TargetTable),
		strings.Join(joinConditions, " AND "),
		myIdent(bulkOriginPKTokenColumn),
		myIdent(bulkOriginPKTokenColumn),
		myIdent(bulkStageIDColumn),
	)
}
