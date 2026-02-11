package migration

import (
	"fmt"
	"strings"
	"sync"
)

type IDTracker struct {
	mu     sync.RWMutex
	idMaps map[string]map[string]int64 // originTable -> (originPK -> newPK)
}

func NewIDTracker() *IDTracker {
	return &IDTracker{
		idMaps: make(map[string]map[string]int64),
	}
}

func (t *IDTracker) Record(originTable string, originPK interface{}, newPK int64) {
	t.mu.Lock()
	defer t.mu.Unlock()

	if _, ok := t.idMaps[originTable]; !ok {
		t.idMaps[originTable] = make(map[string]int64)
	}
	t.idMaps[originTable][formatPK(originPK)] = newPK
}

func (t *IDTracker) Lookup(originTable string, originPK interface{}) (int64, bool) {
	t.mu.RLock()
	defer t.mu.RUnlock()

	tableMap, ok := t.idMaps[originTable]
	if !ok {
		return 0, false
	}
	newPK, ok := tableMap[formatPK(originPK)]
	return newPK, ok
}

func (t *IDTracker) Clear() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.idMaps = make(map[string]map[string]int64)
}

// Handles both single values and composite PKs (passed as []interface{}).
// Composite keys are joined with "|" separator.
func formatPK(pk interface{}) string {
	switch v := pk.(type) {
	case []interface{}:
		parts := make([]string, len(v))
		for i, p := range v {
			parts[i] = fmt.Sprintf("%v", p)
		}
		return strings.Join(parts, "|")
	default:
		return fmt.Sprintf("%v", v)
	}
}
