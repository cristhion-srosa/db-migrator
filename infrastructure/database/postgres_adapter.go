package database

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	_ "github.com/lib/pq"

	"db-migrator/domain/entity"
	"db-migrator/domain/port"
)

type PostgresAdapter struct {
	db     *sql.DB
	tx     *sql.Tx
	dbName string
}

// execer returns the active transaction if one exists, otherwise the db connection.
// This allows all methods to transparently work inside a global transaction.
type dbExecer interface {
	ExecContext(ctx context.Context, query string, args ...interface{}) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...interface{}) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...interface{}) *sql.Row
}

func (a *PostgresAdapter) execer() dbExecer {
	if a.tx != nil {
		return a.tx
	}
	return a.db
}

func (a *PostgresAdapter) Connect(ctx context.Context, cfg entity.ConnectionConfig) error {
	// Try with SSL first, fall back to without if server doesn't support it
	for _, sslmode := range []string{"require", "disable"} {
		dsn := fmt.Sprintf("host=%s port=%d user=%s password=%s dbname=%s sslmode=%s",
			cfg.Host, cfg.Port, cfg.User, cfg.Password, cfg.Database, sslmode)

		db, err := sql.Open("postgres", dsn)
		if err != nil {
			continue
		}

		if err := db.PingContext(ctx); err != nil {
			db.Close()
			if sslmode == "require" {
				continue
			}
			return fmt.Errorf("failed to ping postgres: %w", err)
		}

		a.db = db
		a.dbName = cfg.Database
		return nil
	}

	return fmt.Errorf("failed to connect to postgres: all SSL modes exhausted")
}

func (a *PostgresAdapter) Close() error {
	if a.db != nil {
		return a.db.Close()
	}
	return nil
}

func (a *PostgresAdapter) IntrospectSchema(ctx context.Context) (*entity.SchemaInfo, error) {
	tableMap := make(map[string]*entity.TableInfo)
	var tableOrder []string
	enumMap := make(map[string]entity.EnumInfo)
	var enumOrder []string

	// 1. Get all tables with approximate row counts (single query)
	tableRows, err := a.db.QueryContext(ctx,
		`SELECT c.relname, GREATEST(c.reltuples::bigint, 0)
		 FROM pg_class c
		 JOIN pg_namespace n ON n.oid = c.relnamespace
		 WHERE n.nspname = 'public' AND c.relkind = 'r'
		 ORDER BY c.relname`)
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

	// 2. Get all enum types in public schema.
	enumRows, err := a.db.QueryContext(ctx,
		`SELECT t.typname, e.enumlabel
		 FROM pg_type t
		 JOIN pg_enum e ON e.enumtypid = t.oid
		 JOIN pg_namespace n ON n.oid = t.typnamespace
		 WHERE n.nspname = 'public'
		 ORDER BY t.typname, e.enumsortorder`)
	if err != nil {
		return nil, fmt.Errorf("failed to query enums: %w", err)
	}
	defer enumRows.Close()

	for enumRows.Next() {
		var typeName, label string
		if err := enumRows.Scan(&typeName, &label); err != nil {
			return nil, err
		}
		if _, exists := enumMap[typeName]; !exists {
			enumOrder = append(enumOrder, typeName)
			enumMap[typeName] = entity.EnumInfo{Name: typeName}
		}
		enumInfo := enumMap[typeName]
		enumInfo.Labels = append(enumInfo.Labels, label)
		enumMap[typeName] = enumInfo
	}
	if err := enumRows.Err(); err != nil {
		return nil, err
	}

	// 3. Get all columns for all tables (single query)
	colRows, err := a.db.QueryContext(ctx,
		`SELECT table_name, column_name, data_type, udt_name, is_nullable, column_default, is_identity, ordinal_position
		 FROM information_schema.columns
		 WHERE table_schema = 'public'
		 ORDER BY table_name, ordinal_position`)
	if err != nil {
		return nil, fmt.Errorf("failed to query columns: %w", err)
	}
	defer colRows.Close()

	for colRows.Next() {
		var tableName string
		var c entity.ColumnInfo
		var udtName string
		var nullable string
		var isIdentity string
		if err := colRows.Scan(&tableName, &c.Name, &c.DataType, &udtName, &nullable, &c.DefaultValue, &isIdentity, &c.OrdinalPos); err != nil {
			return nil, err
		}
		c = normalizePostgresColumn(c, udtName, enumMap)
		c.IsNullable = nullable == "YES"
		c.IsAutoIncrement = strings.EqualFold(isIdentity, "YES") || postgresColumnUsesSequenceDefault(c.DefaultValue)
		if t, ok := tableMap[tableName]; ok {
			t.Columns = append(t.Columns, c)
		}
	}
	if err := colRows.Err(); err != nil {
		return nil, err
	}

	// 4. Get all primary keys for all tables (single query)
	pkRows, err := a.db.QueryContext(ctx,
		`SELECT t.relname, c.conname, a.attname
		 FROM pg_constraint c
		 JOIN pg_class t ON t.oid = c.conrelid
		 JOIN pg_namespace n ON n.oid = t.relnamespace
		 JOIN unnest(c.conkey) WITH ORDINALITY AS k(attnum, ord) ON true
		 JOIN pg_attribute a ON a.attrelid = t.oid AND a.attnum = k.attnum
		 WHERE n.nspname = 'public' AND c.contype = 'p'
		 ORDER BY t.relname, k.ord`)
	if err != nil {
		return nil, fmt.Errorf("failed to query primary keys: %w", err)
	}
	defer pkRows.Close()

	for pkRows.Next() {
		var tableName, constraintName, colName string
		if err := pkRows.Scan(&tableName, &constraintName, &colName); err != nil {
			return nil, err
		}
		if t, ok := tableMap[tableName]; ok {
			t.PrimaryKeyName = constraintName
			t.PrimaryKey = append(t.PrimaryKey, colName)
			for j := range t.Columns {
				if t.Columns[j].Name == colName {
					t.Columns[j].IsPrimaryKey = true
				}
			}
		}
	}
	if err := pkRows.Err(); err != nil {
		return nil, err
	}

	// 5. Get all foreign keys for all tables (single query)
	fkRows, err := a.db.QueryContext(ctx,
		`SELECT
			src.relname AS table_name,
			c.conname AS constraint_name,
			src_attr.attname AS column_name,
			ref.relname AS referenced_table,
			ref_attr.attname AS referenced_column
		 FROM pg_constraint c
		 JOIN pg_class src ON src.oid = c.conrelid
		 JOIN pg_namespace n ON n.oid = src.relnamespace
		 JOIN pg_class ref ON ref.oid = c.confrelid
		 JOIN unnest(c.conkey, c.confkey) WITH ORDINALITY AS keymap(src_attnum, ref_attnum, ord) ON true
		 JOIN pg_attribute src_attr ON src_attr.attrelid = src.oid AND src_attr.attnum = keymap.src_attnum
		 JOIN pg_attribute ref_attr ON ref_attr.attrelid = ref.oid AND ref_attr.attnum = keymap.ref_attnum
		 WHERE n.nspname = 'public' AND c.contype = 'f'
		 ORDER BY src.relname, c.conname, keymap.ord`)
	if err != nil {
		return nil, fmt.Errorf("failed to query foreign keys: %w", err)
	}
	defer fkRows.Close()

	fkAccumulators := make(map[fkAccumulatorKey]*fkAccumulator)
	var fkOrder []fkAccumulatorKey
	for fkRows.Next() {
		var tableName, constraintName, columnName, referencedTable, referencedColumn string
		if err := fkRows.Scan(&tableName, &constraintName, &columnName, &referencedTable, &referencedColumn); err != nil {
			return nil, err
		}
		appendFKPart(fkAccumulators, &fkOrder, tableName, constraintName, columnName, referencedTable, referencedColumn)
	}
	if err := fkRows.Err(); err != nil {
		return nil, err
	}
	flushFKAccumulators(tableMap, fkAccumulators, fkOrder)

	// 6. Get all unique indexes/constraints for all tables (single query via pg_catalog)
	ucRows, err := a.db.QueryContext(ctx,
		`SELECT t.relname, i.relname, a.attname
		 FROM pg_index ix
		 JOIN pg_class t ON ix.indrelid = t.oid
		 JOIN pg_class i ON ix.indexrelid = i.oid
		 JOIN pg_namespace n ON t.relnamespace = n.oid
		 CROSS JOIN LATERAL unnest(ix.indkey) WITH ORDINALITY AS k(attnum, ord)
		 JOIN pg_attribute a ON a.attrelid = t.oid AND a.attnum = k.attnum
		 WHERE ix.indisunique AND NOT ix.indisprimary AND n.nspname = 'public'
		 ORDER BY t.relname, i.relname, k.ord`)
	if err != nil {
		return nil, fmt.Errorf("failed to query unique constraints: %w", err)
	}
	defer ucRows.Close()

	// Group columns by (table, constraint)
	type ucKey struct{ table, constraint string }
	ucMap := make(map[ucKey][]string)
	var ucOrder []ucKey
	for ucRows.Next() {
		var tableName, constraintName, colName string
		if err := ucRows.Scan(&tableName, &constraintName, &colName); err != nil {
			return nil, err
		}
		key := ucKey{tableName, constraintName}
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

	triggers, err := loadPostgresTriggers(ctx, a.execer())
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

func loadPostgresTriggers(ctx context.Context, queryer dbExecer) ([]entity.TriggerInfo, error) {
	rows, err := queryer.QueryContext(ctx,
		`SELECT
			tg.tgname,
			cls.relname,
			tg.tgtype::integer,
			tg.tgenabled,
			pg_get_triggerdef(tg.oid, true),
			pg_get_functiondef(proc.oid),
			tg.tgisinternal,
			COALESCE(tg.tgparentid, 0)::bigint,
			proc_ns.nspname,
			proc.proname
		 FROM pg_trigger tg
		 JOIN pg_class cls ON cls.oid = tg.tgrelid
		 JOIN pg_namespace tbl_ns ON tbl_ns.oid = cls.relnamespace
		 LEFT JOIN pg_proc proc ON proc.oid = tg.tgfoid
		 LEFT JOIN pg_namespace proc_ns ON proc_ns.oid = proc.pronamespace
		 WHERE tbl_ns.nspname = 'public'
		 ORDER BY cls.relname, tg.tgname`,
	)
	if err != nil {
		return nil, fmt.Errorf("failed postgres trigger catalog query pg_trigger for schema public: %w", err)
	}
	defer rows.Close()

	triggers := make([]entity.TriggerInfo, 0)
	for rows.Next() {
		var row postgresTriggerCatalogRow
		var functionDefinition sql.NullString
		var functionSchema sql.NullString
		var functionName sql.NullString
		if err := rows.Scan(
			&row.Name,
			&row.Table,
			&row.TypeBits,
			&row.EnabledMode,
			&row.DefinitionSQL,
			&functionDefinition,
			&row.IsInternal,
			&row.ParentID,
			&functionSchema,
			&functionName,
		); err != nil {
			return nil, fmt.Errorf("scan postgres trigger catalog row: %w", err)
		}
		if functionDefinition.Valid {
			row.FunctionDefinitionSQL = functionDefinition.String
		}
		if functionSchema.Valid {
			row.FunctionSchema = functionSchema.String
		}
		if functionName.Valid {
			row.FunctionName = functionName.String
		}

		trigger, included, err := normalizePostgresTrigger(row)
		if err != nil {
			return nil, fmt.Errorf("normalize postgres trigger %s on %s: %w", row.Name, row.Table, err)
		}
		if included {
			triggers = append(triggers, trigger)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate postgres trigger catalog rows: %w", err)
	}

	return triggers, nil
}

func (a *PostgresAdapter) FetchRows(ctx context.Context, table string, req port.FetchRowsRequest) ([]map[string]interface{}, error) {
	query, args, err := buildFetchQuery(
		table,
		req,
		func(identifier string) string { return `"` + identifier + `"` },
		func(index int) string { return fmt.Sprintf("$%d", index) },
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

func (a *PostgresAdapter) InsertRow(ctx context.Context, table string, values map[string]interface{}, pkColumn string) (interface{}, error) {
	cols := make([]string, 0, len(values))
	vals := make([]interface{}, 0, len(values))
	placeholders := make([]string, 0, len(values))

	i := 1
	for col, val := range values {
		cols = append(cols, `"`+col+`"`)
		vals = append(vals, val)
		placeholders = append(placeholders, fmt.Sprintf("$%d", i))
		i++
	}

	query := fmt.Sprintf(`INSERT INTO "%s" (%s) VALUES (%s)`,
		table, strings.Join(cols, ", "), strings.Join(placeholders, ", "))

	if pkColumn != "" {
		query += fmt.Sprintf(` RETURNING "%s"`, pkColumn)
		var newID interface{}
		err := a.execer().QueryRowContext(ctx, query, vals...).Scan(&newID)
		if err != nil {
			return nil, fmt.Errorf("failed to insert into %s: %w", table, err)
		}
		return normalizeReturnedPK(newID), nil
	}

	_, err := a.execer().ExecContext(ctx, query, vals...)
	if err != nil {
		return nil, fmt.Errorf("failed to insert into %s: %w", table, err)
	}
	return nil, nil
}

func (a *PostgresAdapter) InsertBatch(ctx context.Context, table string, columns []string, rows [][]interface{}, pkColumn string, skipDuplicates bool) ([]interface{}, error) {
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
	sb.WriteString(fmt.Sprintf(`INSERT INTO "%s" (`, table))
	for i, col := range columns {
		if i > 0 {
			sb.WriteString(", ")
		}
		sb.WriteString(`"` + col + `"`)
	}
	sb.WriteString(") VALUES ")

	paramIdx := 1
	allArgs := make([]interface{}, 0, len(columns)*len(rows))
	for i, row := range rows {
		if i > 0 {
			sb.WriteString(", ")
		}
		sb.WriteString("(")
		for j := range columns {
			if j > 0 {
				sb.WriteString(", ")
			}
			sb.WriteString(fmt.Sprintf("$%d", paramIdx))
			paramIdx++
			allArgs = append(allArgs, row[j])
		}
		sb.WriteString(")")
	}

	if skipDuplicates {
		sb.WriteString(" ON CONFLICT DO NOTHING")
	}

	if pkColumn != "" && !skipDuplicates {
		sb.WriteString(fmt.Sprintf(` RETURNING "%s"`, pkColumn))
		queryRows, err := exec.QueryContext(ctx, sb.String(), allArgs...)
		if err != nil {
			return nil, fmt.Errorf("batch insert into %s: %w", table, err)
		}
		defer queryRows.Close()

		var pks []interface{}
		for queryRows.Next() {
			var pk interface{}
			if err := queryRows.Scan(&pk); err != nil {
				return nil, fmt.Errorf("scan returned pk: %w", err)
			}
			pks = append(pks, normalizeReturnedPK(pk))
		}
		if err := queryRows.Err(); err != nil {
			return nil, fmt.Errorf("iterating returned pks: %w", err)
		}

		if localTx != nil {
			if err := localTx.Commit(); err != nil {
				return nil, fmt.Errorf("commit batch insert: %w", err)
			}
		}
		return pks, nil
	}

	_, err := exec.ExecContext(ctx, sb.String(), allArgs...)
	if err != nil {
		return nil, fmt.Errorf("batch insert into %s: %w", table, err)
	}

	if localTx != nil {
		if err := localTx.Commit(); err != nil {
			return nil, fmt.Errorf("commit batch insert: %w", err)
		}
	}
	return nil, nil
}

func normalizeReturnedPK(value interface{}) interface{} {
	switch v := value.(type) {
	case []byte:
		return string(v)
	default:
		return v
	}
}

func postgresColumnUsesSequenceDefault(value *string) bool {
	return value != nil && strings.Contains(strings.ToLower(strings.TrimSpace(*value)), "nextval(")
}

func (a *PostgresAdapter) GetRowCount(ctx context.Context, table string) (int64, error) {
	var count int64
	err := a.execer().QueryRowContext(ctx, fmt.Sprintf(`SELECT COUNT(*) FROM "%s"`, table)).Scan(&count)
	return count, err
}

func (a *PostgresAdapter) CountWhere(ctx context.Context, table, condition string) (int64, error) {
	var count int64
	query := fmt.Sprintf(`SELECT COUNT(*) FROM "%s" WHERE %s`, table, condition)
	err := a.execer().QueryRowContext(ctx, query).Scan(&count)
	return count, err
}

func (a *PostgresAdapter) CountDuplicatesAcrossTables(ctx context.Context, table1 string, cols1 []string, table2 string, cols2 []string) (int64, error) {
	var count int64
	conditions := make([]string, len(cols1))
	for i := range cols1 {
		conditions[i] = fmt.Sprintf(`t1."%s" = t2."%s"`, cols1[i], cols2[i])
	}
	query := fmt.Sprintf(`SELECT COUNT(*) FROM "%s" t1 INNER JOIN "%s" t2 ON %s`,
		table1, table2, strings.Join(conditions, " AND "))
	err := a.execer().QueryRowContext(ctx, query).Scan(&count)
	return count, err
}

// Disables FK checks by switching to replica role, which skips all triggers
func (a *PostgresAdapter) DisableFKChecks(ctx context.Context) error {
	_, err := a.execer().ExecContext(ctx, "SET session_replication_role = 'replica'")
	return err
}

func (a *PostgresAdapter) EnableFKChecks(ctx context.Context) error {
	_, err := a.execer().ExecContext(ctx, "SET session_replication_role = 'origin'")
	return err
}

func (a *PostgresAdapter) BeginTx(ctx context.Context) error {
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	a.tx = tx
	return nil
}

func (a *PostgresAdapter) CommitTx(ctx context.Context) error {
	if a.tx == nil {
		return nil
	}
	err := a.tx.Commit()
	a.tx = nil
	return err
}

func (a *PostgresAdapter) RollbackTx(ctx context.Context) error {
	if a.tx == nil {
		return nil
	}
	err := a.tx.Rollback()
	a.tx = nil
	return err
}
