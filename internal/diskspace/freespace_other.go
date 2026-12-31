//go:build !unix && !windows

// Package diskspace reports space available to the running process.
package diskspace

// Available returns an unknown capacity on unsupported platforms.
func Available(string) (int64, bool) { return 0, false }
