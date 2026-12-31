package main

import (
	"crypto/rand"
	"log/slog"
	"os/exec"
	"time"

	"kitandbard/internal/backup"
	"kitandbard/internal/server"
	"kitandbard/internal/storage"
)

// newBackup builds the Settings backup download. The encrypted 7z needs the official
// 7-Zip: SEVENZIP names it, otherwise 7zz on the PATH (the image ships it); without one only
// the plain ZIP is offered.
func newBackup(store *storage.Runtime, dataDir string, cfg appConfig, accounts *server.AccountOptions, logger *slog.Logger) (*backup.Service, error) {
	zone := func() *time.Location {
		if household, ok := accounts.Zone.(interface{ Location() *time.Location }); ok {
			return household.Location()
		}
		return cfg.serverZone
	}
	var originals string
	if cfg.modules.Studio() && cfg.media {
		originals = cfg.mediaDir
	}
	return backup.New(backup.Options{Copier: store, DataDir: dataDir, StudioMediaDir: originals, KeyPath: cfg.keyPath, SevenZip: cfg.sevenZip,
		Now: time.Now, Zone: zone, Random: rand.Reader, Logger: logger})
}

// findSevenZip resolves the 7-Zip program once at startup.
func findSevenZip(getenv func(string) string) string {
	if named := getenv("SEVENZIP"); named != "" {
		return named
	}
	path, err := exec.LookPath("7zz")
	if err != nil {
		return ""
	}
	return path
}
