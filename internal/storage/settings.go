package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"kitandbard/internal/storage/playersdb"
)

// Setting returns an independent JSON value, or found=false for an unset key.
func (s *Store) Setting(ctx context.Context, key string) (value json.RawMessage, found bool, err error) {
	if key == "" {
		return nil, false, errors.New("setting key is required")
	}
	valueText, err := playersdb.New(s.tenant.read).GetSetting(ctx, playersdb.GetSettingParams{
		TenantID: "default", Key: key,
	})
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("read setting: %w", err)
	}
	return json.RawMessage(valueText), true, nil
}

// PutSetting stores JSON metadata only; callers own per-setting type validation.
// Never use settings for secrets or audio; those require their dedicated stores.
func (s *Store) PutSetting(ctx context.Context, key string, value json.RawMessage) error {
	if key == "" || !json.Valid(value) {
		return errors.New("setting requires a nonempty key and valid JSON")
	}
	return playersdb.New(s.tenant.write).PutSetting(ctx, playersdb.PutSettingParams{
		TenantID: "default", Key: key, Value: string(value),
	})
}

// DeleteSetting removes a household override; deleting a missing key succeeds.
func (s *Store) DeleteSetting(ctx context.Context, key string) error {
	if key == "" {
		return errors.New("setting key is required")
	}
	return playersdb.New(s.tenant.write).DeleteSetting(ctx, playersdb.DeleteSettingParams{
		TenantID: "default", Key: key,
	})
}
