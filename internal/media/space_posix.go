//go:build !windows

package media

import (
	"errors"
	"syscall"
)

func volumeFull(err error) bool {
	return errors.Is(err, syscall.ENOSPC) || errors.Is(err, syscall.EDQUOT)
}
