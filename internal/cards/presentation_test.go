package cards

import (
	"testing"
	"testing/synctest"

	"kitandbard/internal/actor"
)

func TestPersistedTitlesHydratePresentationOnlyWhenVisibleOnline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, opts := resolverOptions()
		// SQLite persists titles only. Display metadata is fetched once per
		// process when an online player first needs it, not for offline history.
		f.repo.rows["CardA"] = Title{ID: "CardA", Name: "Known story", Version: "v1"}
		r, stop := runResolver(t, opts)
		defer stop()
		historical := actor.Snapshot{Connection: "offline", LastCardID: "CardA", LastCardVersion: "v1"}
		r.Update("ready", []actor.Snapshot{historical}, false)
		synctest.Wait()
		if f.calls.Load() != 0 || f.current().Titles["CardA"] != "Known story" {
			t.Fatal("offline history generated presentation traffic or lost its title")
		}
		idle := historical
		idle.Connection = "online"
		r.Update("ready", []actor.Snapshot{idle}, false)
		synctest.Wait()
		if f.calls.Load() != 1 || f.current().Presentation["CardA"] == nil {
			t.Fatal("live presentation did not hydrate once")
		}
		r.Update("ready", []actor.Snapshot{cardPlayer("CardA", "v1")}, false)
		synctest.Wait()
		if f.calls.Load() != 1 {
			t.Fatal("unchanged artwork metadata was polled")
		}
	})
}
