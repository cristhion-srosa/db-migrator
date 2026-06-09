package database

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"db-migrator/domain/port"
)

func TestBuildFetchQueryMySQLSinglePrimaryKeyKeyset(t *testing.T) {
	query, args, err := buildFetchQuery(
		"users",
		port.FetchRowsRequest{
			Columns: []string{"id", "name"},
			OrderBy: []string{"id"},
			After:   []interface{}{int64(10)},
			Limit:   100,
		},
		func(identifier string) string { return "`" + identifier + "`" },
		func(int) string { return "?" },
	)
	require.NoError(t, err)

	assert.Equal(t, "SELECT `id`, `name` FROM `users` WHERE (`id` > ?) ORDER BY `id` LIMIT ?", query)
	assert.Equal(t, []interface{}{int64(10), 100}, args)
}

func TestBuildFetchQueryPostgresSinglePrimaryKeyKeyset(t *testing.T) {
	query, args, err := buildFetchQuery(
		"users",
		port.FetchRowsRequest{
			Columns: []string{"id", "name"},
			OrderBy: []string{"id"},
			After:   []interface{}{int64(10)},
			Limit:   100,
		},
		func(identifier string) string { return `"` + identifier + `"` },
		func(index int) string { return dollarPlaceholder(index) },
	)
	require.NoError(t, err)

	assert.Equal(t, `SELECT "id", "name" FROM "users" WHERE ("id" > $1) ORDER BY "id" LIMIT $2`, query)
	assert.Equal(t, []interface{}{int64(10), 100}, args)
}

func TestBuildFetchQueryMySQLCompositePrimaryKeyPredicateTwoColumns(t *testing.T) {
	query, args, err := buildFetchQuery(
		"order_items",
		port.FetchRowsRequest{
			Columns: []string{"tenant_id", "sku", "name"},
			OrderBy: []string{"tenant_id", "sku"},
			After:   []interface{}{int64(7), "B"},
			Limit:   50,
		},
		func(identifier string) string { return "`" + identifier + "`" },
		func(int) string { return "?" },
	)
	require.NoError(t, err)

	assert.Equal(
		t,
		"SELECT `tenant_id`, `sku`, `name` FROM `order_items` WHERE (`tenant_id` > ?) OR (`tenant_id` = ? AND `sku` > ?) ORDER BY `tenant_id`, `sku` LIMIT ?",
		query,
	)
	assert.Equal(t, []interface{}{int64(7), int64(7), "B", 50}, args)
}

func TestBuildFetchQueryPostgresCompositePrimaryKeyPredicateThreeColumns(t *testing.T) {
	query, args, err := buildFetchQuery(
		"events",
		port.FetchRowsRequest{
			Columns: []string{"pk1", "pk2", "pk3"},
			OrderBy: []string{"pk1", "pk2", "pk3"},
			After:   []interface{}{int64(1), "A", int64(9)},
			Limit:   25,
		},
		func(identifier string) string { return `"` + identifier + `"` },
		func(index int) string { return dollarPlaceholder(index) },
	)
	require.NoError(t, err)

	assert.Equal(
		t,
		`SELECT "pk1", "pk2", "pk3" FROM "events" WHERE ("pk1" > $1) OR ("pk1" = $2 AND "pk2" > $3) OR ("pk1" = $4 AND "pk2" = $5 AND "pk3" > $6) ORDER BY "pk1", "pk2", "pk3" LIMIT $7`,
		query,
	)
	assert.Equal(t, []interface{}{int64(1), int64(1), "A", int64(1), "A", int64(9), 25}, args)
}

func TestBuildFetchQueryKeysetFirstPageOmitsWhereClause(t *testing.T) {
	query, args, err := buildFetchQuery(
		"users",
		port.FetchRowsRequest{
			Columns: []string{"id", "name"},
			OrderBy: []string{"id"},
			Limit:   10,
		},
		func(identifier string) string { return "`" + identifier + "`" },
		func(int) string { return "?" },
	)
	require.NoError(t, err)

	assert.Equal(t, "SELECT `id`, `name` FROM `users` ORDER BY `id` LIMIT ?", query)
	assert.Equal(t, []interface{}{10}, args)
}

func TestBuildFetchQueryFallbackUsesLimitOffset(t *testing.T) {
	query, args, err := buildFetchQuery(
		"audit_log",
		port.FetchRowsRequest{
			Columns: []string{"message"},
			Limit:   20,
			Offset:  40,
		},
		func(identifier string) string { return `"` + identifier + `"` },
		func(index int) string { return dollarPlaceholder(index) },
	)
	require.NoError(t, err)

	assert.Equal(t, `SELECT "message" FROM "audit_log" ORDER BY 1 LIMIT $1 OFFSET $2`, query)
	assert.Equal(t, []interface{}{20, 40}, args)
}

func dollarPlaceholder(index int) string {
	return fmt.Sprintf("$%d", index)
}
