package database

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	_ "github.com/go-sql-driver/mysql"

	"db-migrator/domain/entity"
	"db-migrator/domain/port"
)

type MySQLAdapter struct {
	db     *sql.DB
	tx     *sql.Tx
	dbName string
}

func (a *MySQLAdapter) execer() dbExecer {
	if a.tx != nil {
		return a.tx
	}
	return a.db
}

func (a *MySQLAdapter) Connect(ctx context.Context, cfg entity.ConnectionConfig) error {
	// Try with TLS first, fall back to without if server doesn't require it
	for _, tls := range []string{"true", "false"} {
		dsn := fmt.Sprintf("%s:%s@tcp(%s:%d)/%s?parseTime=true&multiStatements=true&tls=%s",
			cfg.User, cfg.Password, cfg.Host, cfg.Port, cfg.Database, tls)

		db, err := sql.Open("mysql", dsn)
		if err != nil {
			continue
		}

		if err := db.PingContext(ctx); err != nil {
			db.Close()
			if tls == "true" {
				continue
			}
			return fmt.Errorf("failed to ping mysql: %w", err)
		}

		a.db = db
		a.dbName = cfg.Database
		return nil
	}

	return fmt.Errorf("failed to connect to mysql: all TLS modes exhausted")
}

func (a *MySQLAdapter) Close() error {
	if a.db != nil {
		return a.db.Close()
	}
	return nil
}

func (a *MySQLAdapter) IntrospectSchema(ctx context.Context) (*entity.SchemaInfo, error) {
	tableMap := make(map[string]*entity.TableInfo)
	var tableOrder []string
	enumMap := make(map[string]entity.EnumInfo)
	var enumOrder []string

	// 1. Get all tables with approximate row counts (single query)
	tableRows, err := a.db.QueryContext(ctx,
		`SELECT TABLE_NAME, COALESCE(TABLE_ROWS, 0) FROM information_schema.TABLES
		 WHERE TABLE_SCHEMA = ? AND TABLE_TYPE = 'BASE TABLE'`,
		a.dbName)
	if err != nil {
		return nil, fmt.Errorf("failed to query tables: %w", err)
	}
	defer tableRows.Close()

	for tableRows.Next() {
		var name string
		var rowCount int64
		if err := tableRows.Scan(&name, &rowCount); err != nil {
			return nil, err
		}
		tableMap[name] = &entity.TableInfo{Name: name, RowCount: rowCount}
		tableOrder = append(tableOrder, name)
	}
	if err := tableRows.Err(); err != nil {
		return nil, err
	}

	// 2. Get all columns for all tables (single query)
	colRows, err := a.db.QueryContext(ctx,
		`SELECT TABLE_NAME, COLUMN_NAME, COLUMN_TYPE, IS_NULLABLE, COLUMN_DEFAULT, ORDINAL_POSITION, EXTRA
		 FROM information_schema.COLUMNS
		 WHERE TABLE_SCHEMA = ?
		 ORDER BY TABLE_NAME, ORDINAL_POSITION`,
		a.dbName)
	if err != nil {
		return nil, fmt.Errorf("failed to query columns: %w", err)
	}
	defer colRows.Close()

	for colRows.Next() {
		var tableName string
		var c entity.ColumnInfo
		var nullable string
		var extra string
		if err := colRows.Scan(&tableName, &c.Name, &c.DataType, &nullable, &c.DefaultValue, &c.OrdinalPos, &extra); err != nil {
			return nil, err
		}
		c.IsNullable = nullable == "YES"
		c.IsAutoIncrement = strings.Contains(strings.ToLower(extra), "auto_increment")
		if normalized, enumInfo := normalizeMySQLColumn(tableName, c); enumInfo != nil {
			c = normalized
			if _, exists := enumMap[enumInfo.Name]; !exists {
				enumOrder = append(enumOrder, enumInfo.Name)
			}
			enumMap[enumInfo.Name] = *enumInfo
		} else {
			c = normalized
		}
		if t, ok := tableMap[tableName]; ok {
			t.Columns = append(t.Columns, c)
		}
	}
	if err := colRows.Err(); err != nil {
		return nil, err
	}

	// 3. Get all PKs and FKs for all tables (single query)
	keyRows, err := a.db.QueryContext(ctx,
		`SELECT TABLE_NAME, CONSTRAINT_NAME, COLUMN_NAME, REFERENCED_TABLE_NAME, REFERENCED_COLUMN_NAME, ORDINAL_POSITION
		 FROM information_schema.KEY_COLUMN_USAGE
		 WHERE TABLE_SCHEMA = ?
		 ORDER BY TABLE_NAME, CONSTRAINT_NAME, ORDINAL_POSITION`,
		a.dbName)
	if err != nil {
		return nil, fmt.Errorf("failed to query keys: %w", err)
	}
	defer keyRows.Close()

	fkAccumulators := make(map[fkAccumulatorKey]*fkAccumulator)
	var fkOrder []fkAccumulatorKey
	for keyRows.Next() {
		var tableName, constraintName, colName string
		var refTable, refCol *string
		var ordinal int
		if err := keyRows.Scan(&tableName, &constraintName, &colName, &refTable, &refCol, &ordinal); err != nil {
			return nil, err
		}
		t, ok := tableMap[tableName]
		if !ok {
			continue
		}
		if constraintName == "PRIMARY" {
			t.PrimaryKeyName = constraintName
			t.PrimaryKey = append(t.PrimaryKey, colName)
			for j := range t.Columns {
				if t.Columns[j].Name == colName {
					t.Columns[j].IsPrimaryKey = true
				}
			}
		} else if refTable != nil && refCol != nil {
			appendFKPart(fkAccumulators, &fkOrder, tableName, constraintName, colName, *refTable, *refCol)
		}
	}
	if err := keyRows.Err(); err != nil {
		return nil, err
	}
	flushFKAccumulators(tableMap, fkAccumulators, fkOrder)

	// 4. Get all unique constraints for all tables (single query)
	ucRows, err := a.db.QueryContext(ctx,
		`SELECT TABLE_NAME, INDEX_NAME, COLUMN_NAME
		 FROM information_schema.STATISTICS
		 WHERE TABLE_SCHEMA = ? AND NON_UNIQUE = 0 AND INDEX_NAME != 'PRIMARY'
		 ORDER BY TABLE_NAME, INDEX_NAME, SEQ_IN_INDEX`,
		a.dbName)
	if err != nil {
		return nil, fmt.Errorf("failed to query unique constraints: %w", err)
	}
	defer ucRows.Close()

	type ucKey struct{ table, constraint string }
	ucMap := make(map[ucKey][]string)
	var ucOrder []ucKey
	for ucRows.Next() {
		var tableName, indexName, colName string
		if err := ucRows.Scan(&tableName, &indexName, &colName); err != nil {
			return nil, err
		}
		key := ucKey{tableName, indexName}
		if _, exists := ucMap[key]; !exists {
			ucOrder = append(ucOrder, key)
		}
		ucMap[key] = append(ucMap[key], colName)
	}
	if err := ucRows.Err(); err != nil {
		return nil, err
	}
	for _, key := range ucOrder {
		if t, ok := tableMap[key.table]; ok {
			t.UniqueConstraints = append(t.UniqueConstraints, entity.UniqueConstraint{
				ConstraintName: key.constraint,
				Columns:        ucMap[key],
			})
		}
	}

	triggers, err := loadMySQLTriggers(ctx, a.execer(), a.dbName)
	if err != nil {
		return nil, err
	}

	tables := make([]entity.TableInfo, 0, len(tableOrder))
	for _, name := range tableOrder {
		tables = append(tables, *tableMap[name])
	}

	enums := make([]entity.EnumInfo, 0, len(enumOrder))
	for _, name := range enumOrder {
		enums = append(enums, enumMap[name])
	}

	return &entity.SchemaInfo{
		Tables:   tables,
		Enums:    enums,
		Triggers: triggers,
	}, nil
}

func loadMySQLTriggers(ctx context.Context, queryer dbExecer, dbName string) ([]entity.TriggerInfo, error) {
	rows, err := queryer.QueryContext(ctx,
		`SELECT TRIGGER_NAME, EVENT_OBJECT_TABLE, ACTION_TIMING, EVENT_MANIPULATION, ACTION_STATEMENT, DEFINER, ACTION_ORDER
		 FROM information_schema.TRIGGERS
		 WHERE TRIGGER_SCHEMA = ?
		 ORDER BY EVENT_OBJECT_TABLE, ACTION_TIMING, EVENT_MANIPULATION, ACTION_ORDER, TRIGGER_NAME`,
		dbName,
	)
	if err != nil {
		return nil, fmt.Errorf("failed mysql trigger catalog query INFORMATION_SCHEMA.TRIGGERS for schema %q: %w", dbName, err)
	}
	defer rows.Close()

	triggers := make([]entity.TriggerInfo, 0)
	for rows.Next() {
		var row mysqlTriggerCatalogRow
		var actionOrder sql.NullInt64
		if err := rows.Scan(
			&row.Name,
			&row.Table,
			&row.Timing,
			&row.Event,
			&row.Statement,
			&row.Definer,
			&actionOrder,
		); err != nil {
			return nil, fmt.Errorf("scan mysql trigger catalog row: %w", err)
		}
		if actionOrder.Valid {
			value := int(actionOrder.Int64)
			row.ActionOrder = &value
		}

		trigger, err := normalizeMySQLTrigger(row)
		if err != nil {
			return nil, fmt.Errorf("normalize mysql trigger %s on %s: %w", row.Name, row.Table, err)
		}
		triggers = append(triggers, trigger)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate mysql trigger catalog rows: %w", err)
	}

	return triggers, nil
}

func (a *MySQLAdapter) FetchRows(ctx context.Context, table string, req port.FetchRowsRequest) ([]map[string]interface{}, error) {
	query, args, err := buildFetchQuery(
		table,
		req,
		func(identifier string) string { return "`" + identifier + "`" },
		func(int) string { return "?" },
	)
	if err != nil {
		return nil, fmt.Errorf("build fetch rows query for %s: %w", table, err)
	}

	rows, err := a.execer().QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch rows from %s: %w", table, err)
	}
	defer rows.Close()

	return scanRows(rows, req.Columns)
}

func (a *MySQLAdapter) InsertRow(ctx context.Context, table string, values map[string]interface{}, pkColumn string) (interface{}, error) {
	cols := make([]string, 0, len(values))
	vals := make([]interface{}, 0, len(values))
	placeholders := make([]string, 0, len(values))

	for col, val := range values {
		cols = append(cols, "`"+col+"`")
		vals = append(vals, val)
		placeholders = append(placeholders, "?")
	}

	query := fmt.Sprintf("INSERT INTO `%s` (%s) VALUES (%s)",
		table, strings.Join(cols, ", "), strings.Join(placeholders, ", "))

	result, err := a.execer().ExecContext(ctx, query, vals...)
	if err != nil {
		return 0, fmt.Errorf("failed to insert into %s: %w", table, err)
	}

	if pkColumn != "" {
		lastID, err := result.LastInsertId()
		if err != nil {
			return nil, err
		}
		return lastID, nil
	}
	return nil, nil
}

func (a *MySQLAdapter) InsertBatch(ctx context.Context, table string, columns []string, rows [][]interface{}, pkColumn string, skipDuplicates bool) ([]interface{}, error) {
	if len(rows) == 0 {
		return nil, nil
	}

	// If a global transaction is active, use it directly; otherwise create a local one.
	exec := a.execer()
	var localTx *sql.Tx
	if a.tx == nil {
		var err error
		localTx, err = a.db.BeginTx(ctx, nil)
		if err != nil {
			return nil, fmt.Errorf("begin transaction: %w", err)
		}
		defer localTx.Rollback()
		exec = localTx
	}

	var sb strings.Builder
	if skipDuplicates {
		sb.WriteString("INSERT IGNORE INTO ")
	} else {
		sb.WriteString("INSERT INTO ")
	}
	sb.WriteString("`" + table + "` (")
	for i, col := range columns {
		if i > 0 {
			sb.WriteString(", ")
		}
		sb.WriteString("`" + col + "`")
	}
	sb.WriteString(") VALUES ")

	placeholder := "(" + strings.TrimSuffix(strings.Repeat("?,", len(columns)), ",") + ")"
	allArgs := make([]interface{}, 0, len(columns)*len(rows))
	for i, row := range rows {
		if i > 0 {
			sb.WriteString(", ")
		}
		sb.WriteString(placeholder)
		allArgs = append(allArgs, row...)
	}

	result, err := exec.ExecContext(ctx, sb.String(), allArgs...)
	if err != nil {
		return nil, fmt.Errorf("batch insert into %s: %w", table, err)
	}

	var pks []interface{}
	if pkColumn != "" && !skipDuplicates {
		firstID, err := result.LastInsertId()
		if err != nil {
			return nil, fmt.Errorf("get last insert id: %w", err)
		}
		affected, _ := result.RowsAffected()
		pks = make([]interface{}, affected)
		for i := range pks {
			pks[i] = firstID + int64(i)
		}
	}

	if localTx != nil {
		if err := localTx.Commit(); err != nil {
			return nil, fmt.Errorf("commit batch insert: %w", err)
		}
	}
	return pks, nil
}

func (a *MySQLAdapter) GetRowCount(ctx context.Context, table string) (int64, error) {
	var count int64
	err := a.execer().QueryRowContext(ctx, fmt.Sprintf("SELECT COUNT(*) FROM `%s`", table)).Scan(&count)
	return count, err
}

func (a *MySQLAdapter) CountWhere(ctx context.Context, table, condition string) (int64, error) {
	var count int64
	query := fmt.Sprintf("SELECT COUNT(*) FROM `%s` WHERE %s", table, condition)
	err := a.execer().QueryRowContext(ctx, query).Scan(&count)
	return count, err
}

func (a *MySQLAdapter) CountDuplicatesAcrossTables(ctx context.Context, table1 string, cols1 []string, table2 string, cols2 []string) (int64, error) {
	var count int64
	conditions := make([]string, len(cols1))
	for i := range cols1 {
		conditions[i] = fmt.Sprintf("t1.`%s` = t2.`%s`", cols1[i], cols2[i])
	}
	query := fmt.Sprintf("SELECT COUNT(*) FROM `%s` t1 INNER JOIN `%s` t2 ON %s",
		table1, table2, strings.Join(conditions, " AND "))
	err := a.execer().QueryRowContext(ctx, query).Scan(&count)
	return count, err
}

func (a *MySQLAdapter) DisableFKChecks(ctx context.Context) error {
	_, err := a.execer().ExecContext(ctx, "SET FOREIGN_KEY_CHECKS = 0")
	return err
}

func (a *MySQLAdapter) EnableFKChecks(ctx context.Context) error {
	_, err := a.execer().ExecContext(ctx, "SET FOREIGN_KEY_CHECKS = 1")
	return err
}

func (a *MySQLAdapter) BeginTx(ctx context.Context) error {
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	a.tx = tx
	return nil
}

func (a *MySQLAdapter) CommitTx(ctx context.Context) error {
	if a.tx == nil {
		return nil
	}
	err := a.tx.Commit()
	a.tx = nil
	return err
}

func (a *MySQLAdapter) RollbackTx(ctx context.Context) error {
	if a.tx == nil {
		return nil
	}
	err := a.tx.Rollback()
	a.tx = nil
	return err
}
