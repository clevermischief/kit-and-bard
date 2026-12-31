//go:build !linux

package storage

import "context"

func syncRecoveryDirectory(ctx context.Context, _ string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return ErrRecoveryDurability
}
