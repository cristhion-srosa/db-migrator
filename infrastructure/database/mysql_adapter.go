package database

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	_ "github.com/go-sql-driver/mysql"

	"go-db-migrator/domain/entity"
)

type MySQLAdapter struct {
	db     *sql.DB
	dbName string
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

		count, err := a.GetRowCount(ctx, tables[i].Name)
		if err != nil {
			return nil, err
		}
		tables[i].RowCount = count
	}

	return &entity.SchemaInfo{Tables: tables}, nil
}

func (a *MySQLAdapter) getTables(ctx context.Context) ([]entity.TableInfo, error) {
	rows, err := a.db.QueryContext(ctx,
		"SELECT TABLE_NAME FROM information_schema.TABLES WHERE TABLE_SCHEMA = ? AND TABLE_TYPE = 'BASE TABLE'",
		a.dbName)
	if err != nil {
		return nil, fmt.Errorf("failed to query tables: %w", err)
	}
	defer rows.Close()

	var tables []entity.TableInfo
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		tables = append(tables, entity.TableInfo{Name: name})
	}
	return tables, rows.Err()
}

func (a *MySQLAdapter) getColumns(ctx context.Context, table string) ([]entity.ColumnInfo, error) {
	rows, err := a.db.QueryContext(ctx,
		`SELECT COLUMN_NAME, COLUMN_TYPE, IS_NULLABLE, COLUMN_DEFAULT, ORDINAL_POSITION
		 FROM information_schema.COLUMNS
		 WHERE TABLE_SCHEMA = ? AND TABLE_NAME = ?
		 ORDER BY ORDINAL_POSITION`,
		a.dbName, table)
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

func (a *MySQLAdapter) getPrimaryKey(ctx context.Context, table string) ([]string, error) {
	rows, err := a.db.QueryContext(ctx,
		`SELECT COLUMN_NAME FROM information_schema.KEY_COLUMN_USAGE
		 WHERE TABLE_SCHEMA = ? AND TABLE_NAME = ? AND CONSTRAINT_NAME = 'PRIMARY'
		 ORDER BY ORDINAL_POSITION`,
		a.dbName, table)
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

func (a *MySQLAdapter) getForeignKeys(ctx context.Context, table string) ([]entity.FKInfo, error) {
	rows, err := a.db.QueryContext(ctx,
		`SELECT CONSTRAINT_NAME, COLUMN_NAME, REFERENCED_TABLE_NAME, REFERENCED_COLUMN_NAME
		 FROM information_schema.KEY_COLUMN_USAGE
		 WHERE TABLE_SCHEMA = ? AND TABLE_NAME = ? AND REFERENCED_TABLE_NAME IS NOT NULL`,
		a.dbName, table)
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

func (a *MySQLAdapter) FetchRows(ctx context.Context, table string, columns []string, orderByPK []string, offset, limit int) ([]map[string]interface{}, error) {
	quotedCols := make([]string, len(columns))
	for i, c := range columns {
		quotedCols[i] = "`" + c + "`"
	}

	orderBy := "1"
	if len(orderByPK) > 0 {
		quoted := make([]string, len(orderByPK))
		for i, c := range orderByPK {
			quoted[i] = "`" + c + "`"
		}
		orderBy = strings.Join(quoted, ", ")
	}

	query := fmt.Sprintf("SELECT %s FROM `%s` ORDER BY %s LIMIT ? OFFSET ?",
		strings.Join(quotedCols, ", "), table, orderBy)

	rows, err := a.db.QueryContext(ctx, query, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch rows from %s: %w", table, err)
	}
	defer rows.Close()

	return scanRows(rows, columns)
}

func (a *MySQLAdapter) InsertRow(ctx context.Context, table string, values map[string]interface{}, returnPK bool) (int64, error) {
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

	result, err := a.db.ExecContext(ctx, query, vals...)
	if err != nil {
		return 0, fmt.Errorf("failed to insert into %s: %w", table, err)
	}

	if returnPK {
		return result.LastInsertId()
	}
	return 0, nil
}

func (a *MySQLAdapter) GetRowCount(ctx context.Context, table string) (int64, error) {
	var count int64
	err := a.db.QueryRowContext(ctx, fmt.Sprintf("SELECT COUNT(*) FROM `%s`", table)).Scan(&count)
	return count, err
}

func (a *MySQLAdapter) DisableFKChecks(ctx context.Context) error {
	_, err := a.db.ExecContext(ctx, "SET FOREIGN_KEY_CHECKS = 0")
	return err
}

func (a *MySQLAdapter) EnableFKChecks(ctx context.Context) error {
	_, err := a.db.ExecContext(ctx, "SET FOREIGN_KEY_CHECKS = 1")
	return err
}
