package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"io"
	"os"
	"path/filepath"
	"unicode/utf8"

	"kitandbard/internal/auth"
	"kitandbard/internal/instancelock"
	"kitandbard/internal/modules"
	"kitandbard/internal/storage"
)

// resetPassword is local only. It never starts HTTP, connects to a provider or claims a new account.
func resetPassword(ctx context.Context, getenv func(string) string, input io.Reader) (err error) {
	mode, err := auth.NormalizeMode(getenv("AUTH_MODE"))
	if err != nil || mode != auth.ModeAdmin {
		return errors.New("administrator login must be enabled")
	}
	enabled, err := modules.Parse(getenv("APP_MODULES"))
	if err != nil {
		return err
	}
	dir := getenv("DATA_DIR")
	if dir == "" {
		dir = "data"
	}
	if !hasLoginData(dir) {
		return errors.New("no existing installation in DATA_DIR")
	}
	password, err := readPassword(ctx, input)
	if err != nil {
		return err
	}
	ownership, err := instancelock.Acquire(ctx, dir)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, ownership.Close()) }()
	rt, err := storage.OpenRuntimeModules(ctx, dir, enabled)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, rt.Close(context.WithoutCancel(ctx))) }()
	if err := auth.RecoverPassword(ctx, rt.Foundation, rand.Reader, password); err != nil {
		return errors.New("password reset failed. Check the existing administrator and use a different password of at least 12 characters")
	}
	return nil
}

func hasLoginData(dir string) bool {
	for _, name := range []string{"active-layout.json", "local-layout.json", "tenants/default.db"} {
		if info, err := os.Lstat(filepath.Join(dir, name)); err == nil && info.Mode().IsRegular() {
			return true
		}
	}
	return false
}

// Permit one line ending from a pipe. Spaces are part of the password.
func readPassword(ctx context.Context, input io.Reader) (string, error) {
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	raw, err := io.ReadAll(io.LimitReader(input, 1027))
	defer clear(raw)
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	value := bytes.TrimSuffix(raw, []byte("\n"))
	value = bytes.TrimSuffix(value, []byte("\r"))
	if err != nil || len(value) > 1024 || !utf8.Valid(value) || bytes.ContainsAny(value, "\r\n") || utf8.RuneCount(value) < 12 {
		return "", errors.New("expected one password of at least 12 characters and at most 1024 bytes")
	}
	return string(value), nil
}
