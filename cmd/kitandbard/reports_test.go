package main

import (
	"bytes"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"

	"kitandbard/internal/modules"
)

// Listening reports run wherever Studio's connected services and Players both run:
// the combined layout the household uses, and owner stores (Linux only).
func TestListeningReportsAreBuiltWithBothModules(t *testing.T) {
	for _, separated := range []bool{false, true} {
		name := "combined"
		if separated {
			name = "owners"
		}
		t.Run(name, func(t *testing.T) {
			stores, cfg := persistenceFixture(t, separated)
			cfg.modules = modules.Both
			var logs bytes.Buffer
			logger := slog.New(slog.NewTextHandler(&logs, nil))
			f, err := composeFeatures(t.Context(), stores, cfg, compositionOptions{getenv: func(string) string { return "" }, dataDir: filepath.Dir(cfg.keyPath), logger: logger})
			if err != nil {
				t.Fatal(err)
			}
			defer f.close(slog.New(slog.DiscardHandler))
			if f.accounts.Services == nil || f.players.reports == nil || strings.Contains(logs.String(), "listening reports: unavailable") {
				t.Fatalf("services %v, reporter %v: %s", f.accounts.Services != nil, f.players.reports != nil, logs.String())
			}
		})
	}
}
