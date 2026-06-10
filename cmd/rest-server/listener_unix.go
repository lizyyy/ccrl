//go:build !windows
// +build !windows

package main

import (
	"fmt"
	"log"
	"net"
	"os"
	"strings"
	"time"

	"github.com/coreos/go-systemd/v22/activation"
)

// findListener tries to find a listener via systemd socket activation. If that
// fails, it tries to create a listener on addr.
func findListener(addr string) (listener net.Listener, err error) {
	// try systemd socket activation
	listeners, err := activation.Listeners()
	if err != nil {
		panic(err)
	}

	switch len(listeners) {
	case 0:
		// no listeners found, listen manually
		if strings.HasPrefix(addr, "unix:") { // if we want to listen on a unix socket
			socketPath := strings.TrimPrefix(addr, "unix:")

			// Handle stale socket files left behind by a previous crash.
			if stat, err := os.Stat(socketPath); err == nil {
				if stat.Mode().Type()&os.ModeSocket == 0 {
					return nil, fmt.Errorf("refusing to remove %s: not a socket (mode %s)", socketPath, stat.Mode())
				}
				// It's a socket file — check if another process is still using it.
				conn, dialErr := net.DialTimeout("unix", socketPath, time.Second)
				if dialErr == nil {
					conn.Close()
					return nil, fmt.Errorf("socket %s is already in use by another process", socketPath)
				}
				// Stale socket — safe to remove.
				if err := os.Remove(socketPath); err != nil {
					return nil, fmt.Errorf("failed to remove stale socket %s: %w", socketPath, err)
				}
				log.Printf("removed stale socket %s", socketPath)
			}

			unixAddr, err := net.ResolveUnixAddr("unix", socketPath)
			if err != nil {
				return nil, fmt.Errorf("unable to understand unix address %s: %w", addr, err)
			}
			listener, err = net.ListenUnix("unix", unixAddr)
			if err != nil {
				return nil, fmt.Errorf("listen on %v failed: %w", addr, err)
			}
		} else { // assume tcp
			listener, err = net.Listen("tcp", addr)
			if err != nil {
				return nil, fmt.Errorf("listen on %v failed: %w", addr, err)
			}
		}

		log.Printf("start server on %v", listener.Addr())
		return listener, nil

	case 1:
		// one listener supplied by systemd, use that one
		//
		// for testing, run rest-server with systemd-socket-activate as follows:
		//
		//    systemd-socket-activate -l 8080 ./rest-server
		log.Printf("systemd socket activation mode")
		return listeners[0], nil

	default:
		return nil, fmt.Errorf("got %d listeners from systemd, expected one", len(listeners))
	}
}
