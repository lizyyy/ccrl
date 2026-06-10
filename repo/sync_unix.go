//go:build !windows

package repo

import (
	"errors"
	"runtime"
	"syscall"
)

// isSyncNotSupported reports whether err indicates that the filesystem
// does not support fsync(2).
//
// On macOS the ExFAT driver can return ENOTTY ("inappropriate ioctl for
// device") for fsync.  This is specific to macOS; on other Unix systems
// ENOTTY is treated as a regular I/O error.
//
// https://github.com/restic/restic/issues/4016
// https://github.com/realm/realm-core/issues/5789
func isSyncNotSupported(err error) bool {
	if errors.Is(err, syscall.ENOTSUP) {
		return true
	}
	// macOS-specific: some ExFAT drivers return ENOTTY for fsync.
	return runtime.GOOS == "darwin" && errors.Is(err, syscall.ENOTTY)
}
