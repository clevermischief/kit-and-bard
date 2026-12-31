package storage

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"kitandbard/internal/storage/playersdb"
)

func TestRuntimeRefusesMissingOwnersAndIncompleteCutover(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"foundation.db", "account.db", "library.db", "players.db"} {
		t.Run(name, func(t *testing.T) { t.Parallel(); testMissingRuntimeOwner(t, name) })
	}
	request := cutoverFixture(t, declaredSchema("tenant"))
	if _, err := freezeCombinedStore(t.Context(), request, testRecoverySync); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenRuntime(t.Context(), request.DataDir); !errors.Is(err, ErrSeparatedLayout) {
		t.Fatal("incomplete cutover started combined runtime", err)
	}
}

func testMissingRuntimeOwner(t *testing.T, name string) {
	t.Helper()
	request, r := activatedRuntimeFixture(t)
	if err := r.Close(t.Context()); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(request.DataDir, "cutover", "owners", name)
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenRuntime(t.Context(), request.DataDir); err == nil {
		t.Fatal("missing active owner recreated")
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("refused startup created owner")
	}
}

func TestRuntimeReadinessChecksEveryOwnerAndHonorsCancellation(t *testing.T) {
	t.Parallel()
	_, r := activatedRuntimeFixture(t)
	for _, store := range []*Store{r.Foundation, r.Account, r.Library, r.Players} {
		if _, err := store.tenant.write.ExecContext(t.Context(), testSQL(t, "query-only.sql")); err != nil {
			t.Fatal(err)
		}
		checkErr := r.Check(t.Context())
		if _, err := store.tenant.write.ExecContext(t.Context(), testSQL(t, "query-write.sql")); err != nil {
			t.Fatal(err)
		}
		if checkErr == nil {
			t.Fatal("read-only owner writer reported ready")
		}
		assertPoolPragmas(t, store.tenant.write)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := r.Check(ctx); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if err := r.Check(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := r.Close(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := r.Check(t.Context()); err == nil {
		t.Fatal("closed owner store reported ready")
	}
}

func TestRuntimeRefusesMissingSingletonWithoutRebuildingVault(t *testing.T) {
	t.Parallel()
	request, r := activatedRuntimeFixture(t)
	if err := playersdb.New(r.Players.tenant.write).ClearPlayerCollection(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := r.Close(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenRuntime(t.Context(), request.DataDir); err == nil {
		t.Fatal("incomplete owner store was initialized")
	}
	// A later restart can load the target set after explicit fixture repair.
	db, err := openDatabase(t.Context(), filepath.Join(request.DataDir, "cutover", "owners", "players.db"))
	if err != nil {
		t.Fatal(err)
	}
	if err := playersdb.New(db.write).ImportPlayerCollection(t.Context(), `{"id":1,"tenant_id":"default","revision":0}`); err != nil {
		t.Fatal(err)
	}
	if err := db.close(t.Context()); err != nil {
		t.Fatal(err)
	}
	reopened, err := OpenRuntime(t.Context(), request.DataDir)
	if err != nil {
		t.Fatal(err)
	}
	if err := reopened.Close(t.Context()); err != nil {
		t.Fatal(err)
	}
}

func TestRuntimeCanceledCloseStillClosesEveryOwnerPool(t *testing.T) {
	t.Parallel()
	_, r := activatedRuntimeFixture(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := r.Close(ctx); !errors.Is(err, context.Canceled) {
		t.Fatal("canceled checkpoint error lost", err)
	}
	for _, store := range []*Store{r.Foundation, r.Account, r.Library, r.Players} {
		if err := store.tenant.read.PingContext(t.Context()); err == nil {
			t.Fatal("owner reader left open after close failure")
		}
		if err := store.tenant.write.PingContext(t.Context()); err == nil {
			t.Fatal("owner writer left open after close failure")
		}
	}
}
