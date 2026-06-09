package database

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"db-migrator/domain/entity"
)

func TestBuildPostgresMergeQueryUsesServerSideSelectWithoutReturning(t *testing.T) {
	spec := entity.BulkLoadSpec{
		TargetTable:      "users",
		TargetColumns:    []string{"email"},
		TargetPKColumn:   "id",
		PKGenerationMode: entity.BulkLoadPKGenerationDatabaseDefault,
		SkipDuplicates:   true,
	}

	query := buildPostgresMergeQuery(spec, "bulk_generated")

	assert.Equal(
		t,
		`INSERT INTO "users" ("email", "id") SELECT "email", "id" FROM "bulk_generated" ORDER BY "__stage_id" ON CONFLICT DO NOTHING`,
		query,
	)
	assert.NotContains(t, query, "RETURNING")
}

func TestBuildPostgresCreateTempStageTableQueryPreservesIdentityOnlyWhenRequested(t *testing.T) {
	assert.Equal(
		t,
		`CREATE TEMP TABLE "bulk_raw" (LIKE "users" INCLUDING DEFAULTS) ON COMMIT DROP`,
		buildPostgresCreateTempStageTableQuery("bulk_raw", "users", false),
	)
	assert.Equal(
		t,
		`CREATE TEMP TABLE "bulk_generated" (LIKE "users" INCLUDING DEFAULTS INCLUDING IDENTITY) ON COMMIT DROP`,
		buildPostgresCreateTempStageTableQuery("bulk_generated", "users", true),
	)
}

func TestBuildPostgresReconcileQueryUsesNullSafeUniqueJoin(t *testing.T) {
	spec := entity.BulkLoadSpec{
		TargetTable:    "users",
		TargetPKColumn: "id",
		ReconcileConstraint: &entity.UniqueConstraint{
			ConstraintName: "users_email_key",
			Columns:        []string{"email", "tenant_id"},
		},
	}

	query := buildPostgresReconcileQuery(spec, "bulk_generated")

	assert.Contains(t, query, `t."email" IS NOT DISTINCT FROM s."email"`)
	assert.Contains(t, query, `t."tenant_id" IS NOT DISTINCT FROM s."tenant_id"`)
	assert.Contains(t, query, `SELECT s."__origin_pk_token", t."id"`)
}

func TestMySQLGeneratedPKDefinitionSupportsAutoIncrementAndDefaults(t *testing.T) {
	session := &mysqlBulkLoadSession{
		spec: entity.BulkLoadSpec{TargetTable: "users"},
	}

	autoIncrementDef, err := session.generatedPKDefinition(entity.ColumnInfo{
		Name:            "id",
		DataType:        "bigint unsigned",
		IsAutoIncrement: true,
	})
	require.NoError(t, err)
	assert.Equal(t, "`id` bigint unsigned NOT NULL AUTO_INCREMENT", autoIncrementDef)

	defaultExpr := "(uuid())"
	defaultDef, err := session.generatedPKDefinition(entity.ColumnInfo{
		Name:         "id",
		DataType:     "char(36)",
		DefaultValue: &defaultExpr,
	})
	require.NoError(t, err)
	assert.Equal(t, "`id` char(36) NOT NULL DEFAULT (uuid())", defaultDef)
}

func TestBuildMySQLMergeAndReseedQueries(t *testing.T) {
	spec := entity.BulkLoadSpec{
		TargetTable:      "users",
		TargetColumns:    []string{"email"},
		TargetPKColumn:   "id",
		PKGenerationMode: entity.BulkLoadPKGenerationDatabaseDefault,
		SkipDuplicates:   true,
		ReconcileConstraint: &entity.UniqueConstraint{
			ConstraintName: "users_email_key",
			Columns:        []string{"email"},
		},
	}

	assert.Equal(
		t,
		"INSERT IGNORE INTO `users` (`email`, `id`) SELECT `email`, `id` FROM `bulk_generated` ORDER BY `__stage_id`",
		buildMySQLMergeQuery(spec, "bulk_generated"),
	)
	assert.Equal(
		t,
		"SELECT MAX(s.`id`) FROM `bulk_generated` s JOIN `users` t ON t.`id` = s.`id`",
		buildMySQLInsertedPKMaxQuery(spec, "bulk_generated"),
	)
	assert.Equal(
		t,
		"ALTER TABLE `users` AUTO_INCREMENT = 42",
		buildMySQLReseedQuery("users", 42),
	)
	assert.Contains(t, buildMySQLReconcileQuery(spec, "bulk_generated"), "t.`email` <=> s.`email`")
}

func TestBuildMySQLStageInsertBuildsExpectedPlaceholderMatrix(t *testing.T) {
	query := buildMySQLStageInsert("bulk_raw", []string{bulkStageIDColumn, bulkOriginPKTokenColumn, "email"}, 2)
	assert.Equal(
		t,
		"INSERT INTO `bulk_raw` (`__stage_id`, `__origin_pk_token`, `email`) VALUES (?,?,?), (?,?,?)",
		query,
	)
}
