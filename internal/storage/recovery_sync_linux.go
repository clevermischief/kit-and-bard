package storage

import (
	"context"
	"errors"
	"os"
)

func syncRecoveryDirectory(ctx context.Context, path string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	directory, err := os.Open(path)
	if err != nil {
		return err
	}
	return errors.Join(directory.Sync(), directory.Close(), ctx.Err())
}
