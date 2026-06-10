//go:build !windows
// +build !windows

package main

import (
	"fmt"
	"log"
	"net"
	"os"
	"strings"
	"syscall"

	"github.com/coreos/go-systemd/v22/activation"
)

// isStaleSocket checks whether the file at path is a stale Unix domain socket
// that no process is listening on. It returns true only if the file is a socket
// AND no one is accepting connections on it. Regular files and active sockets
// both return false.
func isStaleSocket(path string) bool {
	fi, err := os.Stat(path)
	if err != nil {
		return false
	}
	// Only consider actual Unix sockets, never regular files or directories
	if fi.Mode()&os.ModeSocket == 0 {
		return false
	}
	// Try to connect: if we can, the socket is still alive
	conn, err := net.Dial("unix", path)
	if err == nil {
		conn.Close()
		return false
	}
	// Connection refused or similar — stale socket
	return true
}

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

			// Remove stale socket file left behind by a previous crash.
			// We only remove if it is truly a dead Unix socket — never a
			// regular file, directory, or an active socket.
			if isStaleSocket(socketPath) {
				log.Printf("removing stale unix socket at %s", socketPath)
				if err := os.Remove(socketPath); err != nil {
					return nil, fmt.Errorf("unable to remove stale socket %s: %w", socketPath, err)
				}
			} else if _, err := os.Stat(socketPath); err == nil {
				// File exists but is not a stale socket (could be a regular
				// file or an active socket) — don't overwrite it.
				return nil, fmt.Errorf("refusing to overwrite existing non-stale file at %s", socketPath)
			}

			unixAddr, err := net.ResolveUnixAddr("unix", socketPath)
			if err != nil {
				return nil, fmt.Errorf("unable to understand unix address %s: %w", addr, err)
			}
			listener, err = net.ListenUnix("unix", unixAddr)
			if err != nil {
				// Provide a helpful hint when bind fails (e.g. active socket
				// that appeared between our check and ListenUnix, or permission
				// issues on the directory).
				if isAddrInUse(err) {
					return nil, fmt.Errorf("listen on %v failed (socket file may still be in use): %w", addr, err)
				}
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

// isAddrInUse reports whether err indicates the address is already in use.
func isAddrInUse(err error) bool {
	if opErr, ok := err.(*net.OpError); ok {
		if sysErr, ok := opErr.Err.(*os.SyscallError); ok {
			return sysErr.Err == syscall.EADDRINUSE
		}
	}
	return false
}
