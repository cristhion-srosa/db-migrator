package database

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	_ "github.com/lib/pq"

	"go-db-migrator/domain/entity"
)

type PostgresAdapter struct {
	db     *sql.DB
	dbName string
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
	tables, err := a.getTables(ctx)
	if err != nil {
		return nil, err
	}

	for i := range tables {
		cols, err := a.getColumns(ctx, tables[i].Name)
		if err != nil {
			return nil, err
		}
		tables[i].Columns = cols

		pk, err := a.getPrimaryKey(ctx, tables[i].Name)
		if err != nil {
			return nil, err
		}
		tables[i].PrimaryKey = pk

		for j := range tables[i].Columns {
			for _, pkCol := range pk {
				if tables[i].Columns[j].Name == pkCol {
					tables[i].Columns[j].IsPrimaryKey = true
				}
			}
		}

		fks, err := a.getForeignKeys(ctx, tables[i].Name)
		if err != nil {
			return nil, err
		}
		tables[i].ForeignKeys = fks
	}

	return &entity.SchemaInfo{Tables: tables}, nil
}

func (a *PostgresAdapter) getTables(ctx context.Context) ([]entity.TableInfo, error) {
	rows, err := a.db.QueryContext(ctx,
		`SELECT c.relname, GREATEST(c.reltuples::bigint, 0)
		 FROM pg_class c
		 JOIN pg_namespace n ON n.oid = c.relnamespace
		 WHERE n.nspname = 'public' AND c.relkind = 'r'
		 ORDER BY c.relname`)
	if err != nil {
		return nil, fmt.Errorf("failed to query tables: %w", err)
	}
	defer rows.Close()

	var tables []entity.TableInfo
	for rows.Next() {
		var name string
		var approxRows int64
		if err := rows.Scan(&name, &approxRows); err != nil {
			return nil, err
		}
		tables = append(tables, entity.TableInfo{Name: name, RowCount: approxRows})
	}
	return tables, rows.Err()
}

func (a *PostgresAdapter) getColumns(ctx context.Context, table string) ([]entity.ColumnInfo, error) {
	rows, err := a.db.QueryContext(ctx,
		`SELECT column_name, data_type, is_nullable, column_default, ordinal_position
		 FROM information_schema.columns
		 WHERE table_schema = 'public' AND table_name = $1
		 ORDER BY ordinal_position`, table)
	if err != nil {
		return nil, fmt.Errorf("failed to query columns for %s: %w", table, err)
	}
	defer rows.Close()

	var cols []entity.ColumnInfo
	for rows.Next() {
		var c entity.ColumnInfo
		var nullable string
		if err := rows.Scan(&c.Name, &c.DataType, &nullable, &c.DefaultValue, &c.OrdinalPos); err != nil {
			return nil, err
		}
		c.IsNullable = nullable == "YES"
		cols = append(cols, c)
	}
	return cols, rows.Err()
}

func (a *PostgresAdapter) getPrimaryKey(ctx context.Context, table string) ([]string, error) {
	rows, err := a.db.QueryContext(ctx,
		`SELECT a.attname
		 FROM pg_index i
		 JOIN pg_attribute a ON a.attrelid = i.indrelid AND a.attnum = ANY(i.indkey)
		 WHERE i.indrelid = $1::regclass AND i.indisprimary
		 ORDER BY array_position(i.indkey, a.attnum)`, table)
	if err != nil {
		return nil, fmt.Errorf("failed to query primary key for %s: %w", table, err)
	}
	defer rows.Close()

	var pk []string
	for rows.Next() {
		var col string
		if err := rows.Scan(&col); err != nil {
			return nil, err
		}
		pk = append(pk, col)
	}
	return pk, rows.Err()
}

func (a *PostgresAdapter) getForeignKeys(ctx context.Context, table string) ([]entity.FKInfo, error) {
	rows, err := a.db.QueryContext(ctx,
		`SELECT
			tc.constraint_name,
			kcu.column_name,
			ccu.table_name AS referenced_table,
			ccu.column_name AS referenced_column
		 FROM information_schema.table_constraints tc
		 JOIN information_schema.key_column_usage kcu
			ON tc.constraint_name = kcu.constraint_name AND tc.table_schema = kcu.table_schema
		 JOIN information_schema.constraint_column_usage ccu
			ON tc.constraint_name = ccu.constraint_name AND tc.table_schema = ccu.table_schema
		 WHERE tc.constraint_type = 'FOREIGN KEY'
			AND tc.table_schema = 'public'
			AND tc.table_name = $1`, table)
	if err != nil {
		return nil, fmt.Errorf("failed to query foreign keys for %s: %w", table, err)
	}
	defer rows.Close()

	var fks []entity.FKInfo
	for rows.Next() {
		var fk entity.FKInfo
		if err := rows.Scan(&fk.ConstraintName, &fk.ColumnName, &fk.ReferencedTable, &fk.ReferencedColumn); err != nil {
			return nil, err
		}
		fks = append(fks, fk)
	}
	return fks, rows.Err()
}

func (a *PostgresAdapter) FetchRows(ctx context.Context, table string, columns []string, orderByPK []string, offset, limit int) ([]map[string]interface{}, error) {
	quotedCols := make([]string, len(columns))
	for i, c := range columns {
		quotedCols[i] = `"` + c + `"`
	}

	orderBy := "1"
	if len(orderByPK) > 0 {
		quoted := make([]string, len(orderByPK))
		for i, c := range orderByPK {
			quoted[i] = `"` + c + `"`
		}
		orderBy = strings.Join(quoted, ", ")
	}

	query := fmt.Sprintf(`SELECT %s FROM "%s" ORDER BY %s LIMIT $1 OFFSET $2`,
		strings.Join(quotedCols, ", "), table, orderBy)

	rows, err := a.db.QueryContext(ctx, query, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch rows from %s: %w", table, err)
	}
	defer rows.Close()

	return scanRows(rows, columns)
}

func (a *PostgresAdapter) InsertRow(ctx context.Context, table string, values map[string]interface{}, returnPK bool) (int64, error) {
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

	if returnPK {
		// Assumes single-column integer PK as first column
		query += " RETURNING " + cols[0]
		var newID int64
		err := a.db.QueryRowContext(ctx, query, vals...).Scan(&newID)
		if err != nil {
			return 0, fmt.Errorf("failed to insert into %s: %w", table, err)
		}
		return newID, nil
	}

	_, err := a.db.ExecContext(ctx, query, vals...)
	if err != nil {
		return 0, fmt.Errorf("failed to insert into %s: %w", table, err)
	}
	return 0, nil
}

func (a *PostgresAdapter) GetRowCount(ctx context.Context, table string) (int64, error) {
	var count int64
	err := a.db.QueryRowContext(ctx, fmt.Sprintf(`SELECT COUNT(*) FROM "%s"`, table)).Scan(&count)
	return count, err
}

// Disables FK checks by switching to replica role, which skips all triggers
func (a *PostgresAdapter) DisableFKChecks(ctx context.Context) error {
	_, err := a.db.ExecContext(ctx, "SET session_replication_role = 'replica'")
	return err
}

func (a *PostgresAdapter) EnableFKChecks(ctx context.Context) error {
	_, err := a.db.ExecContext(ctx, "SET session_replication_role = 'origin'")
	return err
}
