package cards

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"kitandbard/internal/actor"
	"kitandbard/internal/yoto"
)

// A player can keep an older copy of a card than the one Yoto now serves. Yoto
// only answers with its current copy, so that answer stands for the player's
// version: the cover shows and the lookup is not repeated every few minutes.
func TestOlderPlayerCopyStillGetsTheCurrentCover(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, opts := resolverOptions()
		f.repo.rows["CardA"] = Title{ID: "CardA", Name: "Known story", Version: "v1"}
		opts.Fetch = func(context.Context, string) (yoto.CardTitleInfo, error) {
			f.calls.Add(1)
			return yoto.CardTitleInfo{Title: "Known story", UpdatedAt: "v2",
				Presentation: &yoto.CardPresentation{CoverURL: "https://card-content.yotoplay.com/invented.jpg"}}, nil
		}
		r, stop := runResolver(t, opts)
		defer stop()
		r.Update("ready", []actor.Snapshot{cardPlayer("CardA", "v1")}, false)
		synctest.Wait()
		presentation := f.current().Presentation["CardA"]
		if presentation == nil || presentation.CoverURL == "" {
			t.Fatal("a player holding an older card copy got no cover")
		}
		time.Sleep(RetryAfter * 3)
		synctest.Wait()
		if f.calls.Load() != 1 {
			t.Fatalf("lookup repeated %d times for an older player copy", f.calls.Load())
		}
	})
}
