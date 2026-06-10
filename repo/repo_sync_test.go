//go:build !windows
// +build !windows

package repo

import (
	"errors"
	"fmt"
	"os"
	"runtime"
	"syscall"
	"testing"
)

// overrideGOOS sets the package-level goos variable for the duration of a test
// and restores it on cleanup.
func overrideGOOS(t *testing.T, os string) {
	t.Helper()
	old := goos
	goos = os
	t.Cleanup(func() { goos = old })
}

// overrideSyncCall replaces the package-level syncCall with fn and restores the
// original on cleanup.
func overrideSyncCall(t *testing.T, fn func(*os.File) error) {
	t.Helper()
	old := syncCall
	syncCall = fn
	t.Cleanup(func() { syncCall = old })
}

func TestIsMacENOTTY(t *testing.T) {
	tests := []struct {
		name string
		goos string
		err  error
		want bool
	}{
		{"darwin_ENOTTY", "darwin", syscall.ENOTTY, true},
		{"darwin_wrapped_ENOTTY", "darwin", fmt.Errorf("sync: %w", syscall.ENOTTY), true},
		{"darwin_EIO", "darwin", syscall.EIO, false},
		{"darwin_nil", "darwin", nil, false},
		{"linux_ENOTTY", "linux", syscall.ENOTTY, false},
		{"freebsd_ENOTTY", "freebsd", syscall.ENOTTY, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			overrideGOOS(t, tt.goos)
			if got := isMacENOTTY(tt.err); got != tt.want {
				t.Errorf("isMacENOTTY(%v) with GOOS=%q = %v, want %v", tt.err, tt.goos, got, tt.want)
			}
		})
	}
}

func TestSyncFile(t *testing.T) {
	tests := []struct {
		name        string
		goos        string
		syncErr     error
		wantNotSup  bool
		wantErr     error
	}{
		{"success", runtime.GOOS, nil, false, nil},
		{"ENOTSUP_any_platform", runtime.GOOS, syscall.ENOTSUP, true, nil},
		{"ENOTTY_darwin", "darwin", syscall.ENOTTY, true, nil},
		{"ENOTTY_linux_not_ignored", "linux", syscall.ENOTTY, false, syscall.ENOTTY},
		{"EIO_real_error", runtime.GOOS, syscall.EIO, false, syscall.EIO},
		{"wrapped_ENOTSUP", runtime.GOOS, fmt.Errorf("write: %w", syscall.ENOTSUP), true, nil},
		{"wrapped_ENOTTY_darwin", "darwin", fmt.Errorf("write: %w", syscall.ENOTTY), true, nil},
		{"wrapped_ENOTTY_linux", "linux", fmt.Errorf("write: %w", syscall.ENOTTY), false, syscall.ENOTTY},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			overrideGOOS(t, tt.goos)
			overrideSyncCall(t, func(*os.File) error { return tt.syncErr })

			f, err := os.CreateTemp(t.TempDir(), "synctest")
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()

			notSup, err := syncFile(f)
			if notSup != tt.wantNotSup {
				t.Errorf("syncNotSup = %v, want %v", notSup, tt.wantNotSup)
			}
			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Errorf("err = %v, want %v", err, tt.wantErr)
				}
			} else if err != nil {
				t.Errorf("unexpected error: %v", err)
			}
		})
	}
}

func TestSyncDir(t *testing.T) {
	tests := []struct {
		name    string
		goos    string
		syncErr error
		wantErr error
	}{
		{"success", runtime.GOOS, nil, nil},
		{"ENOTSUP_ignored", runtime.GOOS, syscall.ENOTSUP, nil},
		{"ENOENT_ignored", runtime.GOOS, syscall.ENOENT, nil},
		{"EINVAL_ignored", runtime.GOOS, syscall.EINVAL, nil},
		{"ENOTTY_darwin_ignored", "darwin", syscall.ENOTTY, nil},
		{"ENOTTY_linux_not_ignored", "linux", syscall.ENOTTY, syscall.ENOTTY},
		{"EIO_real_error", runtime.GOOS, syscall.EIO, syscall.EIO},
		{"wrapped_ENOTSUP", runtime.GOOS, fmt.Errorf("sync: %w", syscall.ENOTSUP), nil},
		{"wrapped_ENOTTY_darwin", "darwin", fmt.Errorf("sync: %w", syscall.ENOTTY), nil},
		{"wrapped_ENOTTY_linux", "linux", fmt.Errorf("sync: %w", syscall.ENOTTY), syscall.ENOTTY},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			overrideGOOS(t, tt.goos)
			overrideSyncCall(t, func(*os.File) error { return tt.syncErr })

			err := syncDir(t.TempDir())
			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Errorf("err = %v, want %v", err, tt.wantErr)
				}
			} else if err != nil {
				t.Errorf("unexpected error: %v", err)
			}
		})
	}
}
