package media_test

import (
	"testing"

	"golang.org/x/sys/windows"
)

func TestVolumeFullDuringUpload(t *testing.T) {
	checkSpaceError(t, windows.ERROR_HANDLE_DISK_FULL)
	checkSpaceError(t, windows.ERROR_DISK_FULL)
	checkSpaceError(t, windows.ERROR_DISK_QUOTA_EXCEEDED)
}
