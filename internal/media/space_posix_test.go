//go:build !windows

package media_test

import (
	"syscall"
	"testing"
)

func TestVolumeFullDuringUpload(t *testing.T) {
	checkSpaceError(t, syscall.ENOSPC)
	checkSpaceError(t, syscall.EDQUOT)
}
