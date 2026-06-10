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
	"strings"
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

func TestStaleUnixSocket(t *testing.T) {
	// Use a short temp dir to stay within the Unix socket path length limit.
	td, err := os.MkdirTemp("", "rs")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(td) })
	socketPath := filepath.Join(td, "s.sock")

	// Create a stale socket: listen then close without removing the file.
	unixAddr, err := net.ResolveUnixAddr("unix", socketPath)
	if err != nil {
		t.Fatal(err)
	}
	l, err := net.ListenUnix("unix", unixAddr)
	if err != nil {
		t.Fatal(err)
	}
	l.SetUnlinkOnClose(false)
	l.Close()

	// Verify the stale socket file still exists.
	if _, err := os.Stat(socketPath); err != nil {
		t.Fatalf("stale socket file should exist: %v", err)
	}

	// findListener should remove the stale socket and succeed.
	listener, err := findListener("unix:" + socketPath)
	if err != nil {
		t.Fatalf("findListener should succeed with stale socket: %v", err)
	}
	listener.Close()
}

func TestUnixSocketRefuseRegularFile(t *testing.T) {
	td, err := os.MkdirTemp("", "rs")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(td) })
	filePath := filepath.Join(td, "f")

	if err := os.WriteFile(filePath, []byte("data"), 0644); err != nil {
		t.Fatal(err)
	}

	_, err = findListener("unix:" + filePath)
	if err == nil {
		t.Fatal("findListener should fail when path is a regular file")
	}
	if !strings.Contains(err.Error(), "not a socket") {
		t.Fatalf("unexpected error message: %v", err)
	}

	// The regular file must not be deleted.
	if _, err := os.Stat(filePath); err != nil {
		t.Fatal("regular file should not have been deleted")
	}
}

func TestUnixSocketRefuseActiveSocket(t *testing.T) {
	td, err := os.MkdirTemp("", "rs")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(td) })
	socketPath := filepath.Join(td, "a.sock")

	// Create an active listener that is still in use.
	unixAddr, err := net.ResolveUnixAddr("unix", socketPath)
	if err != nil {
		t.Fatal(err)
	}
	l, err := net.ListenUnix("unix", unixAddr)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()

	_, err = findListener("unix:" + socketPath)
	if err == nil {
		t.Fatal("findListener should fail when socket is already in use")
	}
	if !strings.Contains(err.Error(), "already in use") {
		t.Fatalf("unexpected error message: %v", err)
	}
}
