package database

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDecodePostgresTriggerTypeMultiEventRowTrigger(t *testing.T) {
	timing, events, level, err := decodePostgresTriggerType(
		postgresTriggerRowBit |
			postgresTriggerBeforeBit |
			postgresTriggerInsertBit |
			postgresTriggerUpdateBit,
	)

	require.NoError(t, err)
	assert.Equal(t, "BEFORE", timing)
	assert.Equal(t, []string{"INSERT", "UPDATE"}, events)
	assert.Equal(t, "ROW", level)
}

func TestDecodePostgresTriggerTypeDefaultsToAfterStatement(t *testing.T) {
	timing, events, level, err := decodePostgresTriggerType(postgresTriggerDeleteBit)

	require.NoError(t, err)
	assert.Equal(t, "AFTER", timing)
	assert.Equal(t, []string{"DELETE"}, events)
	assert.Equal(t, "STATEMENT", level)
}

func TestDecodePostgresTriggerTypeSupportsInsteadOfTriggers(t *testing.T) {
	timing, events, level, err := decodePostgresTriggerType(
		postgresTriggerRowBit |
			postgresTriggerInsteadBit |
			postgresTriggerUpdateBit,
	)

	require.NoError(t, err)
	assert.Equal(t, "INSTEAD OF", timing)
	assert.Equal(t, []string{"UPDATE"}, events)
	assert.Equal(t, "ROW", level)
}

func TestDecodePostgresTriggerTypeRejectsMissingEventBits(t *testing.T) {
	_, _, _, err := decodePostgresTriggerType(postgresTriggerRowBit | postgresTriggerBeforeBit)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "no event bits")
}

func TestDecodePostgresTriggerTypeRejectsConflictingTimingBits(t *testing.T) {
	_, _, _, err := decodePostgresTriggerType(
		postgresTriggerBeforeBit |
			postgresTriggerInsteadBit |
			postgresTriggerInsertBit,
	)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "both BEFORE and INSTEAD OF")
}

func TestNormalizeTriggerPostgresFiltersInternalAndPartitionCloneRows(t *testing.T) {
	tests := []struct {
		name     string
		row      postgresTriggerCatalogRow
		included bool
	}{
		{
			name: "internal trigger",
			row: postgresTriggerCatalogRow{
				Name:       "audit_insert",
				Table:      "users",
				TypeBits:   postgresTriggerRowBit | postgresTriggerInsertBit,
				IsInternal: true,
			},
			included: false,
		},
		{
			name: "partition clone trigger",
			row: postgresTriggerCatalogRow{
				Name:     "audit_insert_clone",
				Table:    "users_2025",
				TypeBits: postgresTriggerRowBit | postgresTriggerInsertBit,
				ParentID: 42,
			},
			included: false,
		},
		{
			name: "user trigger",
			row: postgresTriggerCatalogRow{
				Name:                  "audit_insert",
				Table:                 "users",
				TypeBits:              postgresTriggerRowBit | postgresTriggerBeforeBit | postgresTriggerInsertBit,
				EnabledMode:           "O",
				DefinitionSQL:         "CREATE TRIGGER audit_insert BEFORE INSERT ON users FOR EACH ROW EXECUTE FUNCTION public.audit_users()",
				FunctionDefinitionSQL: "CREATE OR REPLACE FUNCTION public.audit_users() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RETURN NEW; END; $$",
				FunctionSchema:        "public",
				FunctionName:          "audit_users",
			},
			included: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			trigger, included, err := normalizePostgresTrigger(tt.row)
			require.NoError(t, err)
			assert.Equal(t, tt.included, included)
			if !tt.included {
				assert.Equal(t, "", trigger.Name)
				return
			}

			assert.Equal(t, "audit_insert", trigger.Name)
			assert.Equal(t, "users", trigger.Table)
			assert.Equal(t, "BEFORE", trigger.Timing)
			assert.Equal(t, []string{"INSERT"}, trigger.Events)
			assert.Equal(t, "ROW", trigger.Level)
			assert.Equal(t, "ORIGIN", trigger.EnabledMode)
			assert.Equal(t, "public", trigger.FunctionSchema)
			assert.Equal(t, "audit_users", trigger.FunctionName)
			assert.Contains(t, trigger.FunctionDefinitionSQL, "CREATE OR REPLACE FUNCTION public.audit_users()")
		})
	}
}

func TestNormalizeTriggerPostgresRejectsUnknownEnabledMode(t *testing.T) {
	_, _, err := normalizePostgresTrigger(postgresTriggerCatalogRow{
		Name:        "audit_insert",
		Table:       "users",
		TypeBits:    postgresTriggerRowBit | postgresTriggerInsertBit,
		EnabledMode: "X",
	})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "unsupported postgres trigger enabled mode")
}

func TestNormalizeTriggerPostgresAllowsAbsentOptionalFunctionMetadata(t *testing.T) {
	trigger, included, err := normalizePostgresTrigger(postgresTriggerCatalogRow{
		Name:          "audit_insert",
		Table:         "users",
		TypeBits:      postgresTriggerRowBit | postgresTriggerInsertBit,
		DefinitionSQL: "CREATE TRIGGER audit_insert AFTER INSERT ON users FOR EACH ROW EXECUTE FUNCTION audit_users()",
	})

	require.NoError(t, err)
	assert.True(t, included)
	assert.Equal(t, "", trigger.FunctionSchema)
	assert.Equal(t, "", trigger.FunctionName)
	assert.Equal(t, "", trigger.EnabledMode)
}

func TestBuildMySQLTriggerDefinitionReconstructsCanonicalSQL(t *testing.T) {
	definition, err := buildMySQLTriggerDefinition(mysqlTriggerCatalogRow{
		Name:      "users_audit_before_update",
		Table:     "users",
		Timing:    "before",
		Event:     "update",
		Definer:   "root@localhost",
		Statement: "BEGIN\n  INSERT INTO audit_log(message) VALUES ('user''s name updated');\n  SET NEW.updated_at = NOW();\nEND",
	})

	require.NoError(t, err)
	assert.Equal(t,
		"CREATE DEFINER=`root`@`localhost` TRIGGER `users_audit_before_update` BEFORE UPDATE ON `users` FOR EACH ROW BEGIN\n  INSERT INTO audit_log(message) VALUES ('user''s name updated');\n  SET NEW.updated_at = NOW();\nEND",
		definition,
	)
}

func TestBuildMySQLTriggerDefinitionRejectsMissingStatement(t *testing.T) {
	_, err := buildMySQLTriggerDefinition(mysqlTriggerCatalogRow{
		Name:      "users_audit_before_update",
		Table:     "users",
		Timing:    "BEFORE",
		Event:     "UPDATE",
		Statement: "   ",
	})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "statement is required")
}

func TestNormalizeTriggerMySQLPreservesOptionalMetadata(t *testing.T) {
	actionOrder := 2
	trigger, err := normalizeMySQLTrigger(mysqlTriggerCatalogRow{
		Name:        "users_before_insert",
		Table:       "users",
		Timing:      "BEFORE",
		Event:       "INSERT",
		Statement:   "SET NEW.created_at = NOW()",
		Definer:     "app@%",
		ActionOrder: &actionOrder,
	})

	require.NoError(t, err)
	assert.Equal(t, "users_before_insert", trigger.Name)
	assert.Equal(t, "users", trigger.Table)
	assert.Equal(t, "BEFORE", trigger.Timing)
	assert.Equal(t, []string{"INSERT"}, trigger.Events)
	assert.Equal(t, "ROW", trigger.Level)
	assert.Equal(t, "app@%", trigger.Definer)
	if assert.NotNil(t, trigger.ActionOrder) {
		assert.Equal(t, 2, *trigger.ActionOrder)
		assert.NotSame(t, &actionOrder, trigger.ActionOrder)
	}
}

type stubQueryResponse struct {
	queryContains string
	wantArgs      []driver.Value
	columns       []string
	rows          [][]driver.Value
	err           error
}

type stubQueryDriver struct {
	response stubQueryResponse
}

type stubQueryConn struct {
	response stubQueryResponse
}

type stubRows struct {
	columns []string
	rows    [][]driver.Value
	index   int
}

var stubQueryDriverCounter uint64

func newStubQueryDB(t *testing.T, response stubQueryResponse) *sql.DB {
	t.Helper()

	driverName := fmt.Sprintf("trigger-stub-%d", atomic.AddUint64(&stubQueryDriverCounter, 1))
	sql.Register(driverName, stubQueryDriver{response: response})

	db, err := sql.Open(driverName, "")
	require.NoError(t, err)
	t.Cleanup(func() {
		require.NoError(t, db.Close())
	})
	return db
}

func (d stubQueryDriver) Open(name string) (driver.Conn, error) {
	return stubQueryConn{response: d.response}, nil
}

func (c stubQueryConn) Prepare(query string) (driver.Stmt, error) {
	return nil, errors.New("prepare not implemented")
}

func (c stubQueryConn) Close() error { return nil }

func (c stubQueryConn) Begin() (driver.Tx, error) {
	return nil, errors.New("transactions not implemented")
}

func (c stubQueryConn) QueryContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	if c.response.queryContains != "" && !strings.Contains(query, c.response.queryContains) {
		return nil, fmt.Errorf("unexpected query %q", query)
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		return nil, ctxErr
	}
	if c.response.wantArgs != nil {
		received := make([]driver.Value, len(args))
		for i, arg := range args {
			received[i] = arg.Value
		}
		if !assert.ObjectsAreEqual(c.response.wantArgs, received) {
			return nil, fmt.Errorf("unexpected args %#v", received)
		}
	}
	if c.response.err != nil {
		return nil, c.response.err
	}
	return &stubRows{columns: c.response.columns, rows: c.response.rows}, nil
}

func (r *stubRows) Columns() []string { return r.columns }

func (r *stubRows) Close() error { return nil }

func (r *stubRows) Next(dest []driver.Value) error {
	if r.index >= len(r.rows) {
		return io.EOF
	}
	copy(dest, r.rows[r.index])
	r.index++
	return nil
}

func TestLoadMySQLTriggersBuildsStableInventory(t *testing.T) {
	db := newStubQueryDB(t, stubQueryResponse{
		queryContains: "FROM information_schema.TRIGGERS",
		wantArgs:      []driver.Value{"appdb"},
		columns: []string{
			"TRIGGER_NAME",
			"EVENT_OBJECT_TABLE",
			"ACTION_TIMING",
			"EVENT_MANIPULATION",
			"ACTION_STATEMENT",
			"DEFINER",
			"ACTION_ORDER",
		},
		rows: [][]driver.Value{
			{"accounts_before_insert", "accounts", "BEFORE", "INSERT", "SET NEW.created_at = NOW()", "app@%", int64(1)},
			{"accounts_after_update", "accounts", "AFTER", "UPDATE", "BEGIN\n  INSERT INTO audit_log(message) VALUES ('changed');\nEND", "root@localhost", int64(2)},
		},
	})

	triggers, err := loadMySQLTriggers(context.Background(), db, "appdb")
	require.NoError(t, err)
	require.Len(t, triggers, 2)

	assert.Equal(t, "accounts_before_insert", triggers[0].Name)
	assert.Equal(t, "accounts", triggers[0].Table)
	assert.Equal(t, []string{"INSERT"}, triggers[0].Events)
	if assert.NotNil(t, triggers[0].ActionOrder) {
		assert.Equal(t, 1, *triggers[0].ActionOrder)
	}
	assert.Equal(t,
		"CREATE DEFINER=`app`@`%` TRIGGER `accounts_before_insert` BEFORE INSERT ON `accounts` FOR EACH ROW SET NEW.created_at = NOW()",
		triggers[0].DefinitionSQL,
	)

	assert.Equal(t, "accounts_after_update", triggers[1].Name)
	assert.Equal(t,
		"CREATE DEFINER=`root`@`localhost` TRIGGER `accounts_after_update` AFTER UPDATE ON `accounts` FOR EACH ROW BEGIN\n  INSERT INTO audit_log(message) VALUES ('changed');\nEND",
		triggers[1].DefinitionSQL,
	)
}

func TestLoadMySQLTriggersWrapsCatalogQueryErrors(t *testing.T) {
	db := newStubQueryDB(t, stubQueryResponse{
		queryContains: "FROM information_schema.TRIGGERS",
		wantArgs:      []driver.Value{"appdb"},
		err:           errors.New("mysql catalog offline"),
	})

	_, err := loadMySQLTriggers(context.Background(), db, "appdb")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "failed mysql trigger catalog query INFORMATION_SCHEMA.TRIGGERS")
	assert.Contains(t, err.Error(), "mysql catalog offline")
}

func TestLoadPostgresTriggersFiltersNoiseAndPreservesOptionalMetadata(t *testing.T) {
	db := newStubQueryDB(t, stubQueryResponse{
		queryContains: "FROM pg_trigger tg",
		columns: []string{
			"tgname",
			"relname",
			"tgtype",
			"tgenabled",
			"definition",
			"function_definition",
			"tgisinternal",
			"tgparentid",
			"function_schema",
			"function_name",
		},
		rows: [][]driver.Value{
			{"accounts_internal_sync", "accounts", int64(postgresTriggerRowBit | postgresTriggerInsertBit), "O", "CREATE TRIGGER accounts_internal_sync AFTER INSERT ON accounts FOR EACH ROW EXECUTE FUNCTION public.sync()", "CREATE OR REPLACE FUNCTION public.sync() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RETURN NEW; END; $$", true, int64(0), "public", "sync"},
			{"accounts_partition_clone", "accounts_2025", int64(postgresTriggerRowBit | postgresTriggerInsertBit), "O", "CREATE TRIGGER accounts_partition_clone AFTER INSERT ON accounts_2025 FOR EACH ROW EXECUTE FUNCTION public.audit_accounts()", "CREATE OR REPLACE FUNCTION public.audit_accounts() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RETURN NEW; END; $$", false, int64(7), "public", "audit_accounts"},
			{"accounts_before_insert", "accounts", int64(postgresTriggerRowBit | postgresTriggerBeforeBit | postgresTriggerInsertBit), "A", "CREATE TRIGGER accounts_before_insert BEFORE INSERT ON accounts FOR EACH ROW EXECUTE FUNCTION public.audit_accounts()", "CREATE OR REPLACE FUNCTION public.audit_accounts() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RETURN NEW; END; $$", false, int64(0), "public", "audit_accounts"},
			{"accounts_view_update", "accounts_view", int64(postgresTriggerRowBit | postgresTriggerInsteadBit | postgresTriggerUpdateBit), "", "CREATE TRIGGER accounts_view_update INSTEAD OF UPDATE ON accounts_view FOR EACH ROW EXECUTE FUNCTION rewrite_accounts_view()", nil, false, int64(0), nil, nil},
		},
	})

	triggers, err := loadPostgresTriggers(context.Background(), db)
	require.NoError(t, err)
	require.Len(t, triggers, 2)

	assert.Equal(t, "accounts_before_insert", triggers[0].Name)
	assert.Equal(t, "accounts", triggers[0].Table)
	assert.Equal(t, "BEFORE", triggers[0].Timing)
	assert.Equal(t, []string{"INSERT"}, triggers[0].Events)
	assert.Equal(t, "ROW", triggers[0].Level)
	assert.Equal(t, "ALWAYS", triggers[0].EnabledMode)
	assert.Equal(t, "public", triggers[0].FunctionSchema)
	assert.Equal(t, "audit_accounts", triggers[0].FunctionName)
	assert.Contains(t, triggers[0].FunctionDefinitionSQL, "CREATE OR REPLACE FUNCTION public.audit_accounts()")

	assert.Equal(t, "accounts_view_update", triggers[1].Name)
	assert.Equal(t, "INSTEAD OF", triggers[1].Timing)
	assert.Equal(t, []string{"UPDATE"}, triggers[1].Events)
	assert.Equal(t, "", triggers[1].EnabledMode)
	assert.Equal(t, "", triggers[1].FunctionSchema)
	assert.Equal(t, "", triggers[1].FunctionName)
	assert.Equal(t, "", triggers[1].FunctionDefinitionSQL)
}

func TestLoadPostgresTriggersWrapsCatalogQueryErrors(t *testing.T) {
	db := newStubQueryDB(t, stubQueryResponse{
		queryContains: "FROM pg_trigger tg",
		err:           errors.New("permission denied for pg_trigger"),
	})

	_, err := loadPostgresTriggers(context.Background(), db)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "failed postgres trigger catalog query pg_trigger")
	assert.Contains(t, err.Error(), "permission denied for pg_trigger")
}
