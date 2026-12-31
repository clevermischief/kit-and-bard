package instanceexport

import (
	"errors"
)

func validateSnapshotManifest(manifest ExportManifest, selection Selection) error {
	if manifest.Consistency == CombinedConsistency && len(manifest.OwnerSnapshots) == 0 {
		return nil // Original version-one shape remains valid.
	}
	if manifest.Consistency != OwnerConsistency || manifest.SnapshotStartedAt < 0 || manifest.SnapshotCompletedAt < manifest.SnapshotStartedAt {
		return errors.New("invalid export snapshot boundaries")
	}
	needed := make(map[string]bool)
	if NeedsLibrary(selection.Sections) {
		needed["shared"] = true
	}
	if NeedsPlayers(selection.Sections) {
		needed["players"] = true
	}
	for _, snapshot := range manifest.OwnerSnapshots {
		if !needed[snapshot.Owner] || snapshot.StartedAt < manifest.SnapshotStartedAt || snapshot.CompletedAt < snapshot.StartedAt || snapshot.CompletedAt > manifest.SnapshotCompletedAt {
			return errors.New("invalid export owner snapshot")
		}
		delete(needed, snapshot.Owner)
	}
	if len(needed) != 0 {
		return errors.New("missing export owner snapshot")
	}
	return nil
}
