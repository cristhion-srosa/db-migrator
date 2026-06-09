package database

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"db-migrator/domain/entity"
)

func TestAppendFKPartGroupsCompositeConstraint(t *testing.T) {
	tableMap := map[string]*entity.TableInfo{
		"usuario_aplicativo_assinatura": {Name: "usuario_aplicativo_assinatura"},
	}
	accumulators := make(map[fkAccumulatorKey]*fkAccumulator)
	var order []fkAccumulatorKey

	appendFKPart(
		accumulators,
		&order,
		"usuario_aplicativo_assinatura",
		"usuario_aplicativo_assinatura_aplicativo_empresa_fkey",
		"aplicativo_id_aplicativo",
		"aplicativo_empresa_assinatura",
		"aplicativo_id_aplicativo",
	)
	appendFKPart(
		accumulators,
		&order,
		"usuario_aplicativo_assinatura",
		"usuario_aplicativo_assinatura_aplicativo_empresa_fkey",
		"empresa_assinatura_id_empresa_assinatura",
		"aplicativo_empresa_assinatura",
		"empresa_assinatura_id_empresa_assinatura",
	)

	flushFKAccumulators(tableMap, accumulators, order)

	require.Len(t, tableMap["usuario_aplicativo_assinatura"].ForeignKeys, 1)
	fk := tableMap["usuario_aplicativo_assinatura"].ForeignKeys[0]
	assert.Equal(t, "usuario_aplicativo_assinatura_aplicativo_empresa_fkey", fk.ConstraintName)
	assert.Equal(t, []string{"aplicativo_id_aplicativo", "empresa_assinatura_id_empresa_assinatura"}, fk.Columns)
	assert.Equal(t, []string{"aplicativo_id_aplicativo", "empresa_assinatura_id_empresa_assinatura"}, fk.ReferencedColumns)
}
