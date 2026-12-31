package backup

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"kitandbard/internal/storage"
)

// folder is the top folder inside every archive, so extracting it never scatters files.
const folder = "kit-and-bard-data"

// write stages scrubbed copies, archives them into out and removes the stage.
func (s *Service) write(ctx context.Context, req Spec, out string) (err error) {
	stage, err := os.MkdirTemp(s.work(), "stage-*")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(stage)) }()
	root := filepath.Join(stage, folder)
	if _, err := s.opts.Copier.Backup(ctx, root, storage.BackupOptions{KeepAlerts: req.Encrypted, StudioMediaDir: s.opts.StudioMediaDir}); err != nil {
		return err
	}
	if err := copyFiles(filepath.Join(s.opts.DataDir, "config-snapshots"), filepath.Join(root, "config-snapshots")); err != nil {
		return err
	}
	if req.Encrypted {
		if err := copyFile(s.opts.KeyPath, filepath.Join(root, "master.key")); err != nil {
			return err
		}
	}
	if err := os.WriteFile(filepath.Join(stage, "RESTORE.txt"), []byte(restoreNote(req.Encrypted, s.opts.StudioMediaDir != "")), 0o600); err != nil {
		return err
	}
	if req.Encrypted {
		return s.sevenZip(ctx, stage, out, req)
	}
	return writeZip(ctx, stage, out, s.opts.Now())
}

// sevenZip runs the official 7-Zip with the password on its standard input, never on the
// command line, so no other process can read it.
func (s *Service) sevenZip(ctx context.Context, stage, out string, req Spec) error {
	hide := "-mhe=off"
	if req.HideNames {
		hide = "-mhe=on"
	}
	var stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, s.opts.SevenZip, "a", "-t7z", hide, "-mx=5", "-p", "-y", "-bso0", "-bsp0", "--", out, ".") //nolint:gosec // operator-configured 7-Zip binary with fixed flags
	cmd.Dir = stage
	cmd.Env = []string{"LANG=C.UTF-8", "LC_ALL=C.UTF-8"}
	cmd.Stdin = strings.NewReader(string(req.Password) + "\n")
	cmd.Stderr = &limited{buffer: &stderr, left: 4096}
	if err := cmd.Run(); err != nil {
		s.opts.Logger.WarnContext(ctx, "7-Zip could not make the backup", "error", err, "output", strings.TrimSpace(stderr.String()))
		return ErrUnavailable
	}
	return nil
}

func writeZip(ctx context.Context, stage, out string, now time.Time) error {
	root, err := os.OpenRoot(stage)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	f, err := os.OpenFile(out, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	w := zip.NewWriter(f)
	walk := filepath.WalkDir(stage, func(path string, entry fs.DirEntry, err error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil || path == stage {
			return err
		}
		rel, err := filepath.Rel(stage, path)
		if err != nil {
			return err
		}
		header := &zip.FileHeader{Name: filepath.ToSlash(rel), Method: zip.Deflate, Modified: now}
		if entry.IsDir() {
			header.Name += "/"
			_, err = w.CreateHeader(header)
			return err
		}
		if !entry.Type().IsRegular() {
			return fmt.Errorf("unexpected file in backup stage: %s", rel)
		}
		return zipFile(ctx, w, root, header, rel)
	})
	return errors.Join(walk, w.Close(), f.Close())
}

func zipFile(ctx context.Context, w *zip.Writer, root *os.Root, header *zip.FileHeader, rel string) error {
	dst, err := w.CreateHeader(header)
	if err != nil {
		return err
	}
	src, err := root.Open(rel)
	if err != nil {
		return err
	}
	_, err = io.Copy(dst, cancelReader{ctx, src})
	return errors.Join(err, src.Close())
}

// copyFiles copies the regular files of one directory level and its subdirectories; a
// missing source is an empty one.
func copyFiles(from, to string) error {
	if _, err := os.Lstat(from); errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return filepath.WalkDir(from, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(from, path)
		if err != nil {
			return err
		}
		target := filepath.Join(to, rel)
		switch {
		case entry.IsDir():
			return os.MkdirAll(target, 0o700)
		case entry.Type().IsRegular():
			return copyFile(path, target)
		default:
			return nil // links and devices are never followed into a backup
		}
	})
}

func copyFile(from, to string) error {
	src, err := os.Open(from)
	if err != nil {
		return err
	}
	dst, err := os.OpenFile(to, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return errors.Join(err, src.Close())
	}
	_, err = io.Copy(dst, src)
	return errors.Join(err, src.Close(), dst.Close())
}

// limited keeps the first bytes of 7-Zip's error output for the log.
type limited struct {
	buffer *bytes.Buffer
	left   int
}

func (l *limited) Write(p []byte) (int, error) {
	if l.left > 0 {
		n := min(len(p), l.left)
		l.buffer.Write(p[:n])
		l.left -= n
	}
	return len(p), nil
}

func extension(encrypted bool) string {
	if encrypted {
		return ".7z"
	}
	return ".zip"
}

// defaultName is the local ISO 8601 basic timestamp, the household's name when it has one,
// and what the file is, with no spaces.
func (s *Service) defaultName() string {
	parts := []string{s.opts.Now().In(s.opts.Zone()).Format("20060102T150405-0700")}
	if s.opts.Household != nil {
		if household, err := fileName(s.opts.Household(), false); err == nil {
			parts = append(parts, strings.Join(strings.Fields(strings.TrimSuffix(household, ".zip")), "-"))
		}
	}
	return strings.Join(append(parts, "kit-and-bard-backup"), "-")
}

// fileName checks the parent's name and adds the extension. It refuses anything that could
// leave the download folder or trouble a file system.
func fileName(name string, encrypted bool) (string, error) {
	name = strings.TrimSpace(name)
	for _, ext := range []string{".zip", ".7z"} {
		if strings.HasSuffix(strings.ToLower(name), ext) {
			name = strings.TrimSpace(name[:len(name)-len(ext)])
		}
	}
	if name == "" || utf8.RuneCountInString(name) > 120 || strings.HasPrefix(name, ".") || strings.HasSuffix(name, ".") {
		return "", ErrFileName
	}
	for _, r := range name {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && !strings.ContainsRune(" -_.()+", r) {
			return "", ErrFileName
		}
	}
	return name + extension(encrypted), nil
}
