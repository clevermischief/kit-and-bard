package instancelock

import (
	"context"
	"errors"
	"os"

	"golang.org/x/sys/unix"
)

func acquire(ctx context.Context, f *os.File) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	err := unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB)
	if errors.Is(err, unix.EWOULDBLOCK) || errors.Is(err, unix.EAGAIN) {
		return ErrBusy
	}
	return err
}
