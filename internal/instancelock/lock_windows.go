package instancelock

import (
	"context"
	"errors"
	"os"

	"golang.org/x/sys/windows"
)

func acquire(ctx context.Context, f *os.File) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	err := windows.LockFileEx(windows.Handle(f.Fd()), windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY, 0, 1, 0, &windows.Overlapped{})
	if errors.Is(err, windows.ERROR_LOCK_VIOLATION) {
		return ErrBusy
	}
	return err
}
