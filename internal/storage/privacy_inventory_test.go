package storage

import (
	"slices"
	"testing"
)

// TestPrivacyInventoryCoversEveryDeclaredTable is the schema drift guard required by
// Adding a table to any migration fails until its privacy category and
// reset rule are declared in PrivacyTableInventory.
func TestPrivacyInventoryCoversEveryDeclaredTable(t *testing.T) {
	t.Parallel()
	byOwner, allListed := indexPrivacyInventory(t, PrivacyTableInventory())
	for _, owner := range []string{"foundation", "account", "library", "players", "studio", "catalog"} {
		checkOwnerInventory(t, owner, declaredTables(t, owner), byOwner[owner])
	}
	for _, table := range declaredTables(t, "tenant") {
		if _, ok := allListed[table]; !ok {
			t.Errorf("combined tenant table %q is missing from PrivacyTableInventory", table)
		}
	}
}

func indexPrivacyInventory(t *testing.T, inventory []PrivacyTableEntry) (map[string]map[string]PrivacyTableEntry, map[string]PrivacyTableEntry) {
	t.Helper()
	byOwner := make(map[string]map[string]PrivacyTableEntry)
	allListed := make(map[string]PrivacyTableEntry)
	for _, entry := range inventory {
		checkInventoryEntry(t, entry, allListed)
		allListed[entry.Table] = entry
		if byOwner[entry.Owner] == nil {
			byOwner[entry.Owner] = make(map[string]PrivacyTableEntry)
		}
		byOwner[entry.Owner][entry.Table] = entry
	}
	return byOwner, allListed
}

func checkInventoryEntry(t *testing.T, entry PrivacyTableEntry, seen map[string]PrivacyTableEntry) {
	t.Helper()
	if entry.Table == "" || entry.Owner == "" || entry.Category == "" {
		t.Fatalf("incomplete privacy inventory entry: %+v", entry)
	}
	if _, dup := seen[entry.Table]; dup {
		t.Fatalf("duplicate privacy inventory entry for table %q", entry.Table)
	}
	if entry.Owner == "foundation" {
		if entry.Scope != ScopeFoundation || entry.Reset != ResetKeep {
			t.Errorf("foundation table %q must stay ScopeFoundation + ResetKeep, got %+v", entry.Table, entry)
		}
		return
	}
	if entry.Scope != ScopeHousehold || entry.Reset == ResetKeep {
		t.Errorf("household table %q (%s) must be cleared or reset on Yoto-data reset, got %+v", entry.Table, entry.Owner, entry)
	}
}

func checkOwnerInventory(t *testing.T, owner string, declared []string, listed map[string]PrivacyTableEntry) {
	t.Helper()
	for _, table := range declared {
		if _, ok := listed[table]; !ok {
			t.Errorf("owner %q table %q is missing from PrivacyTableInventory", owner, table)
		}
	}
	for table := range listed {
		if !slices.Contains(declared, table) {
			t.Errorf("PrivacyTableInventory lists unknown table %q for owner %q", table, owner)
		}
	}
}
