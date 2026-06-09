package database

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"db-migrator/domain/entity"
	"db-migrator/domain/port"
	"github.com/lib/pq"
)

type postgresBulkLoadSession struct {
	tx             *sql.Tx
	ownsTx         bool
	spec           entity.BulkLoadSpec
	rawTable       string
	generatedTable string
	stagedRows     int64
	closed         bool
}

func (a *PostgresAdapter) BeginBulkLoad(ctx context.Context, spec entity.BulkLoadSpec) (port.BulkLoadSession, error) {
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

	session := &postgresBulkLoadSession{
		tx:         tx,
		ownsTx:     ownsTx,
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

func (s *postgresBulkLoadSession) init(ctx context.Context) error {
	if err := s.createTempStageTable(ctx, s.rawTable, s.spec.TargetColumns, false); err != nil {
		return err
	}
	if s.generatedTable != "" {
		if err := s.createTempStageTable(ctx, s.generatedTable, mergeColumnsForSpec(s.spec), true); err != nil {
			return err
		}
	}
	return nil
}

func (s *postgresBulkLoadSession) StageRows(ctx context.Context, rows []entity.StagedRow) error {
	if len(rows) == 0 {
		return nil
	}

	copyColumns := append([]string{bulkStageIDColumn, bulkOriginPKTokenColumn}, s.spec.TargetColumns...)
	stmt, err := s.tx.PrepareContext(ctx, pq.CopyIn(s.rawTable, copyColumns...))
	if err != nil {
		return fmt.Errorf("prepare copy into %s: %w", s.rawTable, err)
	}

	for _, row := range rows {
		args := make([]interface{}, 0, len(row.Values)+2)
		args = append(args, row.StageID, nullableToken(row.OriginPKToken))
		args = append(args, row.Values...)
		if _, err := stmt.Exec(args...); err != nil {
			_ = stmt.Close()
			return fmt.Errorf("copy row into %s: %w", s.rawTable, err)
		}
	}
	if _, err := stmt.Exec(); err != nil {
		_ = stmt.Close()
		return fmt.Errorf("flush copy into %s: %w", s.rawTable, err)
	}
	if err := stmt.Close(); err != nil {
		return fmt.Errorf("close copy into %s: %w", s.rawTable, err)
	}

	s.stagedRows += int64(len(rows))
	return nil
}

func (s *postgresBulkLoadSession) Commit(ctx context.Context) (entity.BulkLoadResult, error) {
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

	mappings, err := s.resolveMappings(ctx)
	if err != nil {
		return result, err
	}
	result.IDMappings = mappings

	if s.ownsTx {
		if err := s.tx.Commit(); err != nil {
			return result, fmt.Errorf("commit postgres bulk load: %w", err)
		}
		s.closed = true
		return result, nil
	}

	if err := s.dropTempTables(ctx); err != nil {
		return result, err
	}
	s.closed = true
	return result, nil
}

func (s *postgresBulkLoadSession) Abort(ctx context.Context) error {
	if s.closed {
		return nil
	}
	s.closed = true
	if s.ownsTx {
		return s.tx.Rollback()
	}
	return s.dropTempTables(ctx)
}

func (s *postgresBulkLoadSession) createTempStageTable(
	ctx context.Context,
	tableName string,
	keepColumns []string,
	includeIdentity bool,
) error {
	query := buildPostgresCreateTempStageTableQuery(tableName, s.spec.TargetTable, includeIdentity)
	if _, err := s.tx.ExecContext(ctx, query); err != nil {
		return fmt.Errorf("create temp table %s: %w", tableName, err)
	}

	keepSet := make(map[string]struct{}, len(keepColumns))
	for _, column := range keepColumns {
		keepSet[column] = struct{}{}
	}

	actions := []string{
		fmt.Sprintf("ADD COLUMN %s BIGINT NOT NULL", pgIdent(bulkStageIDColumn)),
		fmt.Sprintf("ADD COLUMN %s TEXT", pgIdent(bulkOriginPKTokenColumn)),
	}
	for _, column := range s.spec.TargetTableInfo.Columns {
		if _, ok := keepSet[column.Name]; ok {
			continue
		}
		actions = append(actions, fmt.Sprintf("DROP COLUMN %s", pgIdent(column.Name)))
	}
	alter := fmt.Sprintf("ALTER TABLE %s %s", pgIdent(tableName), strings.Join(actions, ", "))
	if _, err := s.tx.ExecContext(ctx, alter); err != nil {
		return fmt.Errorf("prepare temp table %s: %w", tableName, err)
	}
	return nil
}

func (s *postgresBulkLoadSession) populateGeneratedStage(ctx context.Context) error {
	query := buildPostgresPopulateGeneratedQuery(s.rawTable, s.generatedTable, s.spec.TargetColumns)
	if _, err := s.tx.ExecContext(ctx, query); err != nil {
		return fmt.Errorf("populate generated temp table %s: %w", s.generatedTable, err)
	}
	return nil
}

func (s *postgresBulkLoadSession) mergeIntoTarget(ctx context.Context) (int64, error) {
	query := buildPostgresMergeQuery(s.spec, s.sourceTable())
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

func (s *postgresBulkLoadSession) resolveMappings(ctx context.Context) ([]entity.BulkLoadResolvedID, error) {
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

func (s *postgresBulkLoadSession) resolveExistingPKMappings(ctx context.Context) ([]entity.BulkLoadResolvedID, error) {
	pkColumns := s.spec.TargetTableInfo.PrimaryKey
	if len(pkColumns) == 0 {
		return nil, nil
	}
	query := buildPostgresExistingPKMappingQuery(s.rawTable, pkColumns)
	rows, err := s.tx.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("resolve staged PK mappings for %s: %w", s.spec.TargetTable, err)
	}
	defer rows.Close()
	return scanResolvedMappings(rows, len(pkColumns))
}

func (s *postgresBulkLoadSession) resolveSourcePKMappings(ctx context.Context) ([]entity.BulkLoadResolvedID, error) {
	query := buildPostgresSourcePKMappingQuery(s.sourceTable(), s.spec.TargetPKColumn)
	rows, err := s.tx.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("resolve staged generated PK mappings for %s: %w", s.spec.TargetTable, err)
	}
	defer rows.Close()
	return scanResolvedMappings(rows, 1)
}

func (s *postgresBulkLoadSession) resolveReconciledMappings(ctx context.Context) ([]entity.BulkLoadResolvedID, error) {
	query := buildPostgresReconcileQuery(s.spec, s.sourceTable())
	rows, err := s.tx.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("reconcile staged PK mappings for %s: %w", s.spec.TargetTable, err)
	}
	defer rows.Close()
	return scanResolvedMappings(rows, 1)
}

func (s *postgresBulkLoadSession) dropTempTables(ctx context.Context) error {
	tables := []string{s.rawTable}
	if s.generatedTable != "" {
		tables = append(tables, s.generatedTable)
	}
	for _, tableName := range tables {
		query := fmt.Sprintf("DROP TABLE IF EXISTS %s", pgIdent(tableName))
		if _, err := s.tx.ExecContext(ctx, query); err != nil {
			return fmt.Errorf("drop temp table %s: %w", tableName, err)
		}
	}
	return nil
}

func (s *postgresBulkLoadSession) sourceTable() string {
	if s.generatedTable != "" {
		return s.generatedTable
	}
	return s.rawTable
}

func nullableToken(token string) interface{} {
	if strings.TrimSpace(token) == "" {
		return nil
	}
	return token
}

func pgIdent(identifier string) string {
	return `"` + identifier + `"`
}

func pgColumnList(columns []string) string {
	quoted := make([]string, len(columns))
	for i, column := range columns {
		quoted[i] = pgIdent(column)
	}
	return strings.Join(quoted, ", ")
}

func buildPostgresCreateTempStageTableQuery(tableName, targetTable string, includeIdentity bool) string {
	options := []string{"INCLUDING DEFAULTS"}
	if includeIdentity {
		options = append(options, "INCLUDING IDENTITY")
	}
	return fmt.Sprintf(
		`CREATE TEMP TABLE %s (LIKE %s %s) ON COMMIT DROP`,
		pgIdent(tableName),
		pgIdent(targetTable),
		strings.Join(options, " "),
	)
}

func buildPostgresPopulateGeneratedQuery(rawTable, generatedTable string, columns []string) string {
	allColumns := append([]string{bulkStageIDColumn, bulkOriginPKTokenColumn}, columns...)
	columnList := pgColumnList(allColumns)
	return fmt.Sprintf(
		`INSERT INTO %s (%s) SELECT %s FROM %s ORDER BY %s`,
		pgIdent(generatedTable),
		columnList,
		columnList,
		pgIdent(rawTable),
		pgIdent(bulkStageIDColumn),
	)
}

func buildPostgresMergeQuery(spec entity.BulkLoadSpec, sourceTable string) string {
	columns := mergeColumnsForSpec(spec)
	columnList := pgColumnList(columns)
	query := fmt.Sprintf(
		`INSERT INTO %s (%s) SELECT %s FROM %s ORDER BY %s`,
		pgIdent(spec.TargetTable),
		columnList,
		columnList,
		pgIdent(sourceTable),
		pgIdent(bulkStageIDColumn),
	)
	if spec.SkipDuplicates {
		query += ` ON CONFLICT DO NOTHING`
	}
	return query
}

func buildPostgresExistingPKMappingQuery(stageTable string, pkColumns []string) string {
	return fmt.Sprintf(
		`SELECT %s, %s FROM %s WHERE %s IS NOT NULL AND %s <> '' ORDER BY %s`,
		pgIdent(bulkOriginPKTokenColumn),
		pgColumnList(pkColumns),
		pgIdent(stageTable),
		pgIdent(bulkOriginPKTokenColumn),
		pgIdent(bulkOriginPKTokenColumn),
		pgIdent(bulkStageIDColumn),
	)
}

func buildPostgresSourcePKMappingQuery(stageTable, pkColumn string) string {
	return fmt.Sprintf(
		`SELECT %s, %s FROM %s WHERE %s IS NOT NULL AND %s <> '' ORDER BY %s`,
		pgIdent(bulkOriginPKTokenColumn),
		pgIdent(pkColumn),
		pgIdent(stageTable),
		pgIdent(bulkOriginPKTokenColumn),
		pgIdent(bulkOriginPKTokenColumn),
		pgIdent(bulkStageIDColumn),
	)
}

func buildPostgresReconcileQuery(spec entity.BulkLoadSpec, sourceTable string) string {
	joinConditions := make([]string, 0, len(spec.ReconcileConstraint.Columns))
	for _, column := range spec.ReconcileConstraint.Columns {
		joinConditions = append(
			joinConditions,
			fmt.Sprintf("t.%s IS NOT DISTINCT FROM s.%s", pgIdent(column), pgIdent(column)),
		)
	}
	return fmt.Sprintf(
		`SELECT s.%s, t.%s
		 FROM %s s
		 JOIN %s t ON %s
		 WHERE s.%s IS NOT NULL AND s.%s <> ''
		 ORDER BY s.%s`,
		pgIdent(bulkOriginPKTokenColumn),
		pgIdent(spec.TargetPKColumn),
		pgIdent(sourceTable),
		pgIdent(spec.TargetTable),
		strings.Join(joinConditions, " AND "),
		pgIdent(bulkOriginPKTokenColumn),
		pgIdent(bulkOriginPKTokenColumn),
		pgIdent(bulkStageIDColumn),
	)
}
