//go:build !windows
// +build !windows

package main

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestUnixSocket(t *testing.T) {
	td := t.TempDir()

	// this is the socket we'll listen on and connect to
	tempSocket := filepath.Join(td, "sock")

	// create some content and parent dirs
	if err := os.MkdirAll(filepath.Join(td, "data", "repo1"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(td, "data", "repo1", "config"), []byte("foo"), 0700); err != nil {
		t.Fatal(err)
	}

	// run the following twice, to test that the server will
	// cleanup its socket file when quitting, which won't happen
	// if it doesn't exit gracefully
	for i := 0; i < 2; i++ {
		err := testServerWithArgs([]string{
			"--no-auth",
			"--path", filepath.Join(td, "data"),
			"--listen", fmt.Sprintf("unix:%s", tempSocket),
		}, time.Second, func(ctx context.Context, _ *restServerApp) error {
			// custom client that will talk HTTP to unix socket
			client := http.Client{
				Transport: &http.Transport{
					DialContext: func(_ context.Context, _, _ string) (net.Conn, error) {
						return net.Dial("unix", tempSocket)
					},
				},
			}
			for _, test := range []struct {
				Path       string
				StatusCode int
			}{
				{"/repo1/", http.StatusMethodNotAllowed},
				{"/repo1/config", http.StatusOK},
				{"/repo2/config", http.StatusNotFound},
			} {
				req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://ignored"+test.Path, nil)
				if err != nil {
					return err
				}
				resp, err := client.Do(req)
				if err != nil {
					return err
				}
				err = resp.Body.Close()
				if err != nil {
					return err
				}
				if resp.StatusCode != test.StatusCode {
					return fmt.Errorf("expected %d from server, instead got %d (path %s)", test.StatusCode, resp.StatusCode, test.Path)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}

// createStaleSocket creates a Unix domain socket listener and immediately
// closes it, leaving behind a socket file that no process is accepting
// connections on — simulating what happens after a crash.
func createStaleSocket(t *testing.T, path string) {
	t.Helper()
	addr, err := net.ResolveUnixAddr("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	ln, err := net.ListenUnix("unix", addr)
	if err != nil {
		t.Fatal(err)
	}
	// Simulate a crash: disable automatic unlink so the socket file
	// survives the listener being closed.
	ln.SetUnlinkOnClose(false)
	// Close the listener, leaving the socket file on disk
	if err := ln.Close(); err != nil {
		t.Fatal(err)
	}
	// Verify the socket file exists
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("stale socket file not created: %v", err)
	}
}

// TestStaleSocketRemoval verifies that the server starts successfully even
// when a stale (dead) socket file from a previous crash exists at the
// listen path.
func TestStaleSocketRemoval(t *testing.T) {
	td := t.TempDir()
	tempSocket := filepath.Join(td, "sock")

	if err := os.MkdirAll(filepath.Join(td, "data", "repo1"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(td, "data", "repo1", "config"), []byte("foo"), 0700); err != nil {
		t.Fatal(err)
	}

	// Create a stale socket file (bound then closed — no one accepting)
	createStaleSocket(t, tempSocket)

	// Server should start successfully, replacing the stale socket
	err := testServerWithArgs([]string{
		"--no-auth",
		"--path", filepath.Join(td, "data"),
		"--listen", fmt.Sprintf("unix:%s", tempSocket),
	}, 5*time.Second, func(ctx context.Context, _ *restServerApp) error {
		client := http.Client{
			Transport: &http.Transport{
				DialContext: func(_ context.Context, _, _ string) (net.Conn, error) {
					return net.Dial("unix", tempSocket)
				},
			},
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://ignored/repo1/config", nil)
		if err != nil {
			return err
		}
		resp, err := client.Do(req)
		if err != nil {
			return err
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return fmt.Errorf("expected 200, got %d", resp.StatusCode)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("server failed to start with stale socket: %v", err)
	}
}

// TestRegularFileNotOverwritten verifies that the server refuses to start
// (and does NOT delete the file) when a regular file exists at the socket
// path.
func TestRegularFileNotOverwritten(t *testing.T) {
	td := t.TempDir()
	tempSocket := filepath.Join(td, "sock")

	if err := os.MkdirAll(filepath.Join(td, "data", "repo1"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(td, "data", "repo1", "config"), []byte("foo"), 0700); err != nil {
		t.Fatal(err)
	}

	// Create a regular (non-socket) file at the socket path
	importantContent := []byte("important data do not delete")
	if err := os.WriteFile(tempSocket, importantContent, 0644); err != nil {
		t.Fatal(err)
	}

	// Server should fail to start
	err := testServerWithArgs([]string{
		"--no-auth",
		"--path", filepath.Join(td, "data"),
		"--listen", fmt.Sprintf("unix:%s", tempSocket),
	}, 5*time.Second, func(ctx context.Context, _ *restServerApp) error {
		// If we reach here the server started, which is wrong — but
		// return an error so the test fails clearly.
		return fmt.Errorf("server should not have started with a regular file at socket path")
	})
	if err == nil {
		t.Fatal("expected error when regular file exists at socket path, got nil")
	}

	// Verify the regular file was NOT deleted
	data, err := os.ReadFile(tempSocket)
	if err != nil {
		t.Fatalf("regular file was deleted or unreadable: %v", err)
	}
	if string(data) != string(importantContent) {
		t.Fatalf("regular file content was modified: got %q, want %q", data, importantContent)
	}
}

// TestActiveSocketNotOverwritten verifies that the server refuses to start
// when an active (live) Unix socket is already listening at the path.
func TestActiveSocketNotOverwritten(t *testing.T) {
	td := t.TempDir()
	tempSocket := filepath.Join(td, "sock")

	if err := os.MkdirAll(filepath.Join(td, "data", "repo1"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(td, "data", "repo1", "config"), []byte("foo"), 0700); err != nil {
		t.Fatal(err)
	}

	// Start a real listener that will keep the socket alive
	addr, err := net.ResolveUnixAddr("unix", tempSocket)
	if err != nil {
		t.Fatal(err)
	}
	activeLn, err := net.ListenUnix("unix", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer activeLn.Close()

	// Accept connections in background so isStaleSocket's Dial succeeds
	go func() {
		for {
			conn, err := activeLn.Accept()
			if err != nil {
				return
			}
			conn.Close()
		}
	}()

	// Server should fail because the socket is actively in use
	err = testServerWithArgs([]string{
		"--no-auth",
		"--path", filepath.Join(td, "data"),
		"--listen", fmt.Sprintf("unix:%s", tempSocket),
	}, 5*time.Second, func(ctx context.Context, _ *restServerApp) error {
		return fmt.Errorf("server should not have started with an active socket")
	})
	if err == nil {
		t.Fatal("expected error when active socket exists, got nil")
	}
}

// TestIsStaleSocket directly tests the isStaleSocket helper function.
func TestIsStaleSocket(t *testing.T) {
	td := t.TempDir()

	t.Run("nonexistent path", func(t *testing.T) {
		if isStaleSocket(filepath.Join(td, "nonexistent")) {
			t.Error("expected false for nonexistent path")
		}
	})

	t.Run("regular file", func(t *testing.T) {
		f := filepath.Join(td, "regular")
		if err := os.WriteFile(f, []byte("data"), 0644); err != nil {
			t.Fatal(err)
		}
		if isStaleSocket(f) {
			t.Error("expected false for regular file")
		}
	})

	t.Run("stale socket", func(t *testing.T) {
		s := filepath.Join(td, "stale.sock")
		createStaleSocket(t, s)
		if !isStaleSocket(s) {
			t.Error("expected true for stale socket")
		}
	})

	t.Run("active socket", func(t *testing.T) {
		s := filepath.Join(td, "active.sock")
		addr, err := net.ResolveUnixAddr("unix", s)
		if err != nil {
			t.Fatal(err)
		}
		ln, err := net.ListenUnix("unix", addr)
		if err != nil {
			t.Fatal(err)
		}
		defer ln.Close()
		go func() {
			for {
				conn, err := ln.Accept()
				if err != nil {
					return
				}
				conn.Close()
			}
		}()
		if isStaleSocket(s) {
			t.Error("expected false for active socket")
		}
	})
}
