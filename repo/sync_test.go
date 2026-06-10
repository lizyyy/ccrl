package repo

import (
	"errors"
	"fmt"
	"runtime"
	"syscall"
	"testing"
)

// fakeSyncer implements fileSyncer by returning a preconfigured error.
type fakeSyncer struct{ err error }

func (f *fakeSyncer) Sync() error { return f.err }

func TestSyncFile_Success(t *testing.T) {
	sup, err := syncFile(&fakeSyncer{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if sup {
		t.Fatal("expected syncNotSup=false for successful sync")
	}
}

func TestSyncFile_ENOTSUP(t *testing.T) {
	sup, err := syncFile(&fakeSyncer{err: syscall.ENOTSUP})
	if err != nil {
		t.Fatalf("ENOTSUP should be swallowed, got: %v", err)
	}
	if !sup {
		t.Fatal("expected syncNotSup=true for ENOTSUP")
	}
}

func TestSyncFile_WrappedENOTSUP(t *testing.T) {
	wrapped := fmt.Errorf("fsync: %w", syscall.ENOTSUP)
	sup, err := syncFile(&fakeSyncer{err: wrapped})
	if err != nil {
		t.Fatalf("wrapped ENOTSUP should be swallowed, got: %v", err)
	}
	if !sup {
		t.Fatal("expected syncNotSup=true for wrapped ENOTSUP")
	}
}

func TestSyncFile_EIO_NotSwallowed(t *testing.T) {
	// EIO is a real I/O error on every platform; it must never be silenced.
	sup, err := syncFile(&fakeSyncer{err: syscall.EIO})
	if err == nil {
		t.Fatal("EIO must not be swallowed")
	}
	if sup {
		t.Fatal("expected syncNotSup=false for EIO")
	}
	if !errors.Is(err, syscall.EIO) {
		t.Fatalf("expected EIO, got: %v", err)
	}
}

func TestSyncFile_WrappedEIO_NotSwallowed(t *testing.T) {
	wrapped := fmt.Errorf("disk failure: %w", syscall.EIO)
	sup, err := syncFile(&fakeSyncer{err: wrapped})
	if err == nil {
		t.Fatal("wrapped EIO must not be swallowed")
	}
	if sup {
		t.Fatal("expected syncNotSup=false for wrapped EIO")
	}
	if !errors.Is(err, syscall.EIO) {
		t.Fatalf("expected wrapped EIO, got: %v", err)
	}
}

func TestSyncFile_ENOTTY_CrossPlatform(t *testing.T) {
	// ENOTTY from fsync is only treated as "not supported" on macOS.
	// On every other platform it is a real error that must propagate.
	sup, err := syncFile(&fakeSyncer{err: syscall.ENOTTY})
	if runtime.GOOS == "darwin" {
		if err != nil {
			t.Fatalf("macOS: ENOTTY should be swallowed, got: %v", err)
		}
		if !sup {
			t.Fatal("macOS: expected syncNotSup=true for ENOTTY")
		}
	} else {
		if err == nil {
			t.Fatal("non-darwin: ENOTTY must not be swallowed")
		}
		if sup {
			t.Fatal("non-darwin: expected syncNotSup=false for ENOTTY")
		}
	}
}

func TestSyncFile_EPERM_NotSwallowed(t *testing.T) {
	// EPERM is unrelated to fsync support; verify it propagates.
	sup, err := syncFile(&fakeSyncer{err: syscall.EPERM})
	if err == nil {
		t.Fatal("EPERM must not be swallowed")
	}
	if sup {
		t.Fatal("expected syncNotSup=false for EPERM")
	}
}

func TestIsSyncNotSupported(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want bool
	}{
		{"nil", nil, false},
		{"ENOTSUP", syscall.ENOTSUP, true},
		{"wrapped ENOTSUP", fmt.Errorf("w: %w", syscall.ENOTSUP), true},
		{"EIO", syscall.EIO, false},
		{"wrapped EIO", fmt.Errorf("w: %w", syscall.EIO), false},
		{"EPERM", syscall.EPERM, false},
		{"EBADF", syscall.EBADF, false},
		{"ENOTTY", syscall.ENOTTY, runtime.GOOS == "darwin"},
		{"wrapped ENOTTY", fmt.Errorf("w: %w", syscall.ENOTTY), runtime.GOOS == "darwin"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := isSyncNotSupported(tt.err)
			if got != tt.want {
				t.Errorf("isSyncNotSupported(%v) = %v, want %v (GOOS=%s)",
					tt.err, got, tt.want, runtime.GOOS)
			}
		})
	}
}
