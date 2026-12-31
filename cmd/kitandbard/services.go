package main

import (
	"context"
	"crypto/rand"
	"log/slog"
	"time"

	"kitandbard/internal/services"
	"kitandbard/internal/storage"
	"kitandbard/internal/vault"
	"kitandbard/internal/vault/credential"
)

// newConnectedServices builds the home services a parent connected on the Studio
// store, so a Studio-only install has them. Each service's address and key are sealed with
// the existing master key under their own additional data; the vaults have already created
// it. Calls use this feature's own client: a home service may run on this machine, so
// loopback is allowed here, as it is not for stream checks.
func newConnectedServices(ctx context.Context, store *storage.Store, keyPath string, logger *slog.Logger) (*services.Service, error) {
	key, err := vault.LoadKey(ctx, keyPath, false, rand.Reader)
	if err != nil {
		return nil, err
	}
	defer clear(key)
	sealer, err := credential.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return services.New(services.Options{Repository: store, Client: services.NewClient(), Key: sealer, Random: rand.Reader, Now: time.Now, Logger: logger})
}
