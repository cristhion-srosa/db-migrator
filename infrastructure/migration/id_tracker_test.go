package migration

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestIDTracker_RecordAndLookup(t *testing.T) {
	tracker := NewIDTracker()

	tracker.Record("users", 1, 100)
	tracker.Record("users", 2, 200)
	tracker.Record("orders", 10, 50)

	val, ok := tracker.Lookup("users", 1)
	require.True(t, ok)
	assert.Equal(t, 100, val)

	val, ok = tracker.Lookup("users", 2)
	require.True(t, ok)
	assert.Equal(t, 200, val)

	val, ok = tracker.Lookup("orders", 10)
	require.True(t, ok)
	assert.Equal(t, 50, val)
}

func TestIDTracker_LookupMissing(t *testing.T) {
	tracker := NewIDTracker()

	_, ok := tracker.Lookup("users", 999)
	assert.False(t, ok)

	_, ok = tracker.Lookup("nonexistent", 1)
	assert.False(t, ok)
}

func TestIDTracker_CompositePK(t *testing.T) {
	tracker := NewIDTracker()

	compositePK := []interface{}{1, "abc"}
	tracker.Record("order_items", compositePK, 42)

	val, ok := tracker.Lookup("order_items", compositePK)
	require.True(t, ok)
	assert.Equal(t, 42, val)

	differentPK := []interface{}{1, "xyz"}
	_, ok = tracker.Lookup("order_items", differentPK)
	assert.False(t, ok)
}

func TestIDTracker_Clear(t *testing.T) {
	tracker := NewIDTracker()

	tracker.Record("users", 1, 100)
	tracker.Clear()

	_, ok := tracker.Lookup("users", 1)
	assert.False(t, ok)
}

func TestIDTracker_OverwriteRecord(t *testing.T) {
	tracker := NewIDTracker()

	tracker.Record("users", 1, 100)
	tracker.Record("users", 1, 200)

	val, ok := tracker.Lookup("users", 1)
	require.True(t, ok)
	assert.Equal(t, 200, val)
}

func TestIDTracker_StringPK(t *testing.T) {
	tracker := NewIDTracker()

	tracker.Record("users", "uuid-123", "new-uuid-456")

	val, ok := tracker.Lookup("users", "uuid-123")
	require.True(t, ok)
	assert.Equal(t, "new-uuid-456", val)
}

func TestIDTracker_MapsNumericOriginPKToGeneratedUUID(t *testing.T) {
	tracker := NewIDTracker()

	tracker.Record("users", int64(1), "018f0f61-4f4d-7d6b-9f75-7f5d7a9f5f10")

	val, ok := tracker.Lookup("users", int64(1))
	require.True(t, ok)
	assert.Equal(t, "018f0f61-4f4d-7d6b-9f75-7f5d7a9f5f10", val)
}
