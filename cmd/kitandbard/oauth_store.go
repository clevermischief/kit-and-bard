package main

import (
	"context"
	"log/slog"

	"kitandbard/internal/server"
	"kitandbard/internal/storage"
	"kitandbard/internal/yoto"
)

type oauthSettingsStore struct {
	foundation *storage.Store
}

func (s oauthSettingsStore) LoadOAuthOverrides(ctx context.Context) (yoto.OAuthOverrides, error) {
	row, err := s.foundation.OAuthSettings(ctx)
	if err != nil {
		return yoto.OAuthOverrides{}, err
	}
	return yoto.OAuthOverrides{
		PlayersMode:     row.PlayersMode,
		PlayersClientID: row.PlayersClientID,
		StudioMode:      row.StudioMode,
		StudioClientID:  row.StudioClientID,
		RedirectURI:     row.RedirectURI,
	}, nil
}

func (s oauthSettingsStore) SaveOAuthOverrides(ctx context.Context, overrides yoto.OAuthOverrides) error {
	return s.foundation.SaveOAuthSettings(ctx, storage.OAuthSettingsState{
		PlayersMode:     overrides.PlayersMode,
		PlayersClientID: overrides.PlayersClientID,
		StudioMode:      overrides.StudioMode,
		StudioClientID:  overrides.StudioClientID,
		RedirectURI:     overrides.RedirectURI,
	})
}

func applySavedOAuthSettings(ctx context.Context, store *storage.Runtime, cfg *appConfig) error {
	saved, err := (oauthSettingsStore{foundation: store.Foundation}).LoadOAuthOverrides(ctx)
	if err != nil {
		return err
	}
	resolved, err := yoto.ResolveOAuth(cfg.oauthEnv, saved)
	if err != nil {
		return err
	}
	cfg.oauth.ClientID, cfg.oauth.RedirectURI = resolved.Players.ClientID, resolved.Players.RedirectURI
	cfg.studioOAuth.ClientID, cfg.studioOAuth.RedirectURI = resolved.Studio.ClientID, resolved.Studio.RedirectURI
	return nil
}

func composeAccounts(ctx context.Context, store *storage.Runtime, cfg *appConfig, outbound *yoto.Controls, logger *slog.Logger) (*server.AccountOptions, error) {
	client, err := outbound.Client("default")
	if err != nil {
		return nil, err
	}
	cfg.oauth.HTTP, cfg.studioOAuth.HTTP = client, client
	if err := applySavedOAuthSettings(ctx, store, cfg); err != nil {
		return nil, err
	}
	accounts, err := makeAccounts(ctx, bindAccountStores(store), *cfg, logger)
	if err != nil {
		return nil, err
	}
	accounts.OAuthConfig = server.OAuthSettingsOptions{
		Env:   cfg.oauthEnv,
		Store: oauthSettingsStore{foundation: store.Foundation},
	}
	return accounts, nil
}
