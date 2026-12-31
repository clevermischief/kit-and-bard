//go:build windows

// Package diskspace reports space available to the running process.
package diskspace

import "golang.org/x/sys/windows"

// Available answers the bytes the caller may still use on dir's disk.
func Available(dir string) (int64, bool) {
	path, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return 0, false
	}
	var available, total, free uint64
	if err := windows.GetDiskFreeSpaceEx(path, &available, &total, &free); err != nil {
		return 0, false
	}
	return int64(available), true
}
