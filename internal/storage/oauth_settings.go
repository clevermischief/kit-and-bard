package storage

import (
	"context"

	"kitandbard/internal/storage/foundationdb"
)

// OAuthSettingsState is the persisted foundation record for Yoto OAuth application overrides.
type OAuthSettingsState struct {
	PlayersMode     string
	PlayersClientID string
	StudioMode      string
	StudioClientID  string
	RedirectURI     string
}

// OAuthSettings reads the singleton Yoto OAuth settings record from the foundation store.
func (s *Store) OAuthSettings(ctx context.Context) (OAuthSettingsState, error) {
	row, err := foundationdb.New(s.tenant.read).GetOAuthSettings(ctx)
	if err != nil {
		s.logFailure(ctx, "oauth_settings_read", s.owner, err)
		return OAuthSettingsState{}, err
	}
	return OAuthSettingsState{
		PlayersMode:     row.PlayersMode,
		PlayersClientID: row.PlayersClientID,
		StudioMode:      row.StudioMode,
		StudioClientID:  row.StudioClientID,
		RedirectURI:     row.RedirectUri,
	}, nil
}

// SaveOAuthSettings persists the singleton Yoto OAuth settings record in the foundation store.
func (s *Store) SaveOAuthSettings(ctx context.Context, state OAuthSettingsState) error {
	err := foundationdb.New(s.tenant.write).SaveOAuthSettings(ctx, foundationdb.SaveOAuthSettingsParams{
		PlayersMode:     state.PlayersMode,
		PlayersClientID: state.PlayersClientID,
		StudioMode:      state.StudioMode,
		StudioClientID:  state.StudioClientID,
		RedirectUri:     state.RedirectURI,
	})
	if err != nil {
		s.logFailure(ctx, "oauth_settings_write", s.owner, err)
	}
	return err
}
