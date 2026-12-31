//go:build !linux && !windows

package instancelock

import (
	"context"
	"errors"
	"os"
)

func acquire(_ context.Context, _ *os.File) error {
	return errors.New("instance ownership locking is supported only on Linux and Windows")
}
