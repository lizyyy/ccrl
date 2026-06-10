//go:build !windows
// +build !windows

package repo

import (
	"errors"
	"runtime"
	"syscall"
)

// goos is runtime.GOOS, exposed as a variable so tests can override it
// to exercise the macOS-specific ENOTTY path on any platform.
var goos = runtime.GOOS

// The ExFAT driver on some versions of macOS can return ENOTTY,
// "inappropriate ioctl for device", for fsync.
//
// https://github.com/restic/restic/issues/4016
// https://github.com/realm/realm-core/issues/5789
func isMacENOTTY(err error) bool {
	return goos == "darwin" && errors.Is(err, syscall.ENOTTY)
}
