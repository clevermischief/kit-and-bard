package main

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"kitandbard/internal/backup"
	"kitandbard/internal/builder"
	"kitandbard/internal/media"
	"kitandbard/internal/modules"
	"kitandbard/internal/server"
	"kitandbard/internal/storage"
	"kitandbard/internal/studio"
)

func backupRuntime(t *testing.T, dir string, selection modules.Selection) *storage.Runtime {
	t.Helper()
	rt, err := storage.OpenRuntimeModules(t.Context(), dir, selection)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = rt.Close(context.Background()) })
	return rt
}

func backupMedia(t *testing.T, rt *storage.Runtime, dir string) *media.Service {
	t.Helper()
	files, err := media.New(media.Options{Dir: dir, Store: rt.Studio, Now: time.Now, Available: true})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func backupDownload(t *testing.T, rt *storage.Runtime, dir string, cfg appConfig) *backup.Service {
	t.Helper()
	cfg.keyPath = filepath.Join(dir, "master.key")
	cfg.serverZone = time.UTC
	s, err := newBackup(rt, dir, cfg, &server.AccountOptions{}, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func extractBackup(t *testing.T, s *backup.Service) string {
	t.Helper()
	b, err := s.Build(t.Context(), backup.Spec{FileName: "example"})
	if err != nil {
		t.Fatal(err)
	}
	f, _, err := s.Take(b.Token)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Done(f) }()
	archive, err := zip.NewReader(f, b.Size)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.CopyFS(dir, archive); err != nil {
		t.Fatal(err)
	}
	return filepath.Join(dir, "kit-and-bard-data")
}

func saveBackupSources(t *testing.T, files *media.Service) []media.Item {
	t.Helper()
	var saved []media.Item
	for _, kind := range []string{media.KindPicture, media.KindCover, media.KindAudio} {
		data, ct := "\x89PNG\r\n\x1a\noriginal", "image/png"
		if kind == media.KindAudio {
			data, ct = "ID3recording", "audio/mpeg"
		}
		it, err := files.Save(t.Context(), kind, "original", ct, strings.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		saved = append(saved, it)
	}
	return saved
}

func saveBackupDraft(t *testing.T, s *storage.Store, digest string) (int64, int64) {
	t.Helper()
	now, ctx := time.Now(), t.Context()
	pic := studio.CoverFile{ContentType: "image/png", Data: []byte("\x89PNG\r\n\x1a\noriginal")}
	if err := s.SaveCoverPicture(ctx, now, digest, pic); err != nil {
		t.Fatal(err)
	}
	design := studio.CoverDesign{Version: 1, Background: studio.CoverBackground{Kind: "blend", Colour: "#ffffff"},
		Pictures: []studio.CoverDesignPicture{{Picture: digest, X: 0.5, Y: 0.25, Width: 1, CropWidth: 1, CropHeight: 1, Shape: "none"}}}
	cover, err := s.SaveCover(ctx, now, studio.Cover{Design: design, Image: studio.CoverFile{ContentType: "image/jpeg", Data: []byte("edited")}})
	if err != nil {
		t.Fatal(err)
	}
	draft, err := s.CreateDraft(ctx, now, studio.Body{Draft: builder.Draft{Title: "Book", Cover: builder.KeptCover(cover)}})
	if err != nil {
		t.Fatal(err)
	}
	return draft.ID, cover
}

func TestSettingsBackupRestoresStudioFiles(t *testing.T) {
	for name, selection := range map[string]modules.Selection{"default": modules.Both, "separate": modules.Studio} {
		t.Run(name, func(t *testing.T) {
			checkStudioRestore(t, selection, name == "separate")
		})
	}
}

func checkStudioRestore(t *testing.T, selection modules.Selection, separate bool) {
	t.Helper()
	dir := t.TempDir()
	source := filepath.Join(dir, "studio-media")
	if separate {
		source = t.TempDir()
	}
	rt := backupRuntime(t, dir, selection)
	files := backupMedia(t, rt, source)
	saved := saveBackupSources(t, files)
	draftID, coverID := saveBackupDraft(t, rt.Studio, saved[0].SHA256)
	if err := files.SaveSettings(t.Context(), media.Settings{Enabled: false}); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{".upload-in-progress", "unrelated", strings.Repeat("a", 64)} {
		if err := os.WriteFile(filepath.Join(source, name), []byte("private"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	dest := extractBackup(t, backupDownload(t, rt, dir, appConfig{modules: selection, media: true, mediaDir: source}))
	restored := backupRuntime(t, dest, selection)
	checkBackupDraft(t, restored.Studio, draftID, coverID)
	target := filepath.Join(dest, "studio-media")
	kept := backupMedia(t, restored, target)
	for _, it := range saved {
		checkBackupSource(t, kept, it)
	}
	if entries, err := os.ReadDir(target); err != nil || len(entries) != 2 {
		t.Fatal("expected only two distinct original files", len(entries), err)
	}
}

func checkBackupDraft(t *testing.T, s *storage.Store, draftID, coverID int64) {
	t.Helper()
	draft, err := s.Draft(t.Context(), draftID)
	if err != nil || draft.Body.Cover != builder.KeptCover(coverID) {
		t.Fatal("lost draft link", err)
	}
	c, err := s.Cover(t.Context(), coverID)
	if err != nil || string(c.Image.Data) != "edited" || len(c.Design.Pictures) != 1 || c.Design.Pictures[0].Y != 0.25 {
		t.Fatal("lost cover or crop", err)
	}
	p, err := s.CoverPicture(t.Context(), c.Design.Pictures[0].Picture)
	if err != nil || !bytes.Equal(p.Data, []byte("\x89PNG\r\n\x1a\noriginal")) {
		t.Fatal("lost editable picture", err)
	}
}

func checkBackupSource(t *testing.T, files *media.Service, it media.Item) {
	t.Helper()
	f, got, err := files.Open(t.Context(), it.ID)
	if err != nil {
		t.Fatal("restored file cannot be opened", it.Kind, err)
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(f)
	want := "\x89PNG\r\n\x1a\noriginal"
	if it.Kind == media.KindAudio {
		want = "ID3recording"
	}
	if err != nil || string(data) != want || got.Kind != it.Kind {
		t.Fatal("wrong original", it.Kind, err)
	}
}

func TestSettingsBackupMissingOrChangedMedia(t *testing.T) {
	dir, source := t.TempDir(), t.TempDir()
	rt := backupRuntime(t, dir, modules.Studio)
	items := saveBackupSources(t, backupMedia(t, rt, source))
	path := filepath.Join(source, items[2].SHA256)
	s := backupDownload(t, rt, dir, appConfig{modules: modules.Studio, media: true, mediaDir: source})
	if err := os.WriteFile(path, []byte("ID3different"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, reason := range []string{"changed", "missing"} {
		if reason == "missing" {
			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := s.Build(t.Context(), backup.Spec{FileName: "bad"}); err == nil {
			t.Error("offered an incomplete archive", reason)
		}
	}
	dest := extractBackup(t, backupDownload(t, rt, dir, appConfig{modules: modules.Studio, media: false, mediaDir: source}))
	if _, err := os.Stat(filepath.Join(dest, "studio-media")); !os.IsNotExist(err) {
		t.Fatal("disabled deployment read media", err)
	}
}
