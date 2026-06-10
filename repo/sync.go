package repo

import (
	"errors"
	"os"
	"runtime"
	"syscall"
)

// fileSyncer abstracts the Sync method of os.File for testability.
type fileSyncer interface {
	Sync() error
}

// osFile wraps *os.File to satisfy fileSyncer.
type osFile struct {
	f *os.File
}

func (o *osFile) Sync() error { return o.f.Sync() }

// syncFile calls f.Sync() and returns (true, nil) when the underlying
// filesystem does not support fsync.  Real I/O errors are returned as-is.
func syncFile(f fileSyncer) (syncNotSup bool, err error) {
	err = f.Sync()
	if err != nil && isSyncNotSupported(err) {
		return true, nil
	}
	return false, err
}

// syncDir opens dirname and calls fsync on it.  On Windows this is a no-op.
// Errors that indicate the filesystem does not support directory fsync
// (ENOTSUP, ENOENT, EINVAL, and macOS ENOTTY) are silently ignored.
func syncDir(dirname string) error {
	if runtime.GOOS == "windows" {
		// syncing a directory is not possible on windows
		return nil
	}

	dir, err := os.Open(dirname)
	if err != nil {
		return err
	}
	err = dir.Sync()
	if err != nil && (isSyncNotSupported(err) ||
		errors.Is(err, syscall.ENOENT) ||
		errors.Is(err, syscall.EINVAL)) {
		err = nil
	}
	if err != nil {
		_ = dir.Close()
		return err
	}
	return dir.Close()
}
