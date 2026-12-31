package storage

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"kitandbard/internal/apikey"
	"kitandbard/internal/commandlog"
)

// A household's jukebox becomes an API key with the same secret and everything it could do,
// and its presses move into the command log.
func TestJukeboxBecomesAPIKeyAndItsActivityMovesToTheCommandLog(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	s := previousVersionStore(t, root)
	steps, err := loadMigrations("tenant")
	if err != nil {
		t.Fatal(err)
	}
	backup := filepath.Join(root, "backups", "pre-migration")
	if err := migrate(t.Context(), s.tenant.write, steps[:32], backup, "tenant"); err != nil {
		t.Fatal(err)
	}
	hash := strings.Repeat("c", 64)
	for _, statement := range []string{
		`INSERT INTO jukeboxes(id,tenant_id,name,secret_hash,secret_sealed,all_players,all_cards,controls,schedule,paused,origins,created_at,last_used_at,revision)
		 VALUES (3,'default','Kitchen','` + hash + `','sealed',1,1,'["pause","play","volume"]','[]',0,'[]',5000,0,1)`,
		`INSERT INTO jukebox_activity(jukebox_id,at,player_id,action,card_id,result) VALUES (3,6000,'p1','play','CardA','sent'),(3,7000,'p1','pause','','player_asleep')`,
	} {
		if _, err := s.tenant.write.ExecContext(t.Context(), statement); err != nil {
			t.Fatal(err)
		}
	}
	if err := migrate(t.Context(), s.tenant.write, steps, backup, "tenant"); err != nil {
		t.Fatal(err)
	}
	assertMovedJukebox(t, s, hash)
}

func assertMovedJukebox(t *testing.T, s *Store, hash string) {
	t.Helper()
	j, err := s.KeyBySecret(t.Context(), hash)
	if err != nil {
		t.Fatal("the key's secret must keep working", err)
	}
	want := []string{"cards.read", "page.jukebox", "pause", "people.read", "play", "players.read", "volume"}
	if j.Preset != apikey.PresetJukebox || !slices.Equal(j.Permissions, want) || !j.IsJukebox() || j.SecretSealed != "sealed" {
		t.Fatal("the jukebox lost what it could do", j.Preset, j.Permissions)
	}
	entries, err := s.Commands(t.Context(), commandlog.Filter{Kind: commandlog.KindJukebox, SourceID: 3, Limit: 10})
	if err != nil || len(entries) != 2 {
		t.Fatal("presses did not move to the command log", entries, err)
	}
	if entries[0].At != 7000 || entries[0].Result != "player_asleep" || entries[1].Detail.CardID != "CardA" || entries[1].Source.Name != "Kitchen" {
		t.Fatal("a moved press lost its details", entries)
	}
}
