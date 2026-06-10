package repo

import (
	"errors"
	"syscall"
)

// isSyncNotSupported reports whether err indicates that the filesystem
// does not support fsync.  On Windows, only ENOTSUP is recognised;
// the macOS ENOTTY quirk does not apply.
func isSyncNotSupported(err error) bool {
	return errors.Is(err, syscall.ENOTSUP)
}
