package main

import (
	"os"
	"os/user"
	"path/filepath"
	"runtime"
)

// buildOutputName returns the correct ponzu-server file name
// based on the host Operating System
func buildOutputName() string {
	if runtime.GOOS == "windows" {
		return "ponzu-server.exe"
	}

	return "ponzu-server"
}

// getGOPATHs resolves the list of GOPATH entries. In Go 1.8+ GOPATH can be
// unset (defaulting to $HOME/go) or custom. A custom GOPATH may also contain
// multiple paths, in which case 'go get' uses the first. All entries are
// returned, in order, so callers can honor a project that lives in any of them.
func getGOPATHs() ([]string, error) {
	gopath := os.Getenv("GOPATH")
	if gopath == "" {
		// not set, find the default
		usr, err := user.Current()
		if err != nil {
			return nil, err
		}
		return []string{filepath.Join(usr.HomeDir, "go")}, nil
	}

	// GOPATH may hold multiple paths separated by the OS list separator
	// (':' on Unix, ';' on Windows). filepath.SplitList parses this the same
	// way the go tool does, including dropping empty entries.
	var gopaths []string
	for _, gp := range filepath.SplitList(gopath) {
		if gp != "" {
			gopaths = append(gopaths, gp)
		}
	}
	if len(gopaths) == 0 {
		usr, err := user.Current()
		if err != nil {
			return nil, err
		}
		return []string{filepath.Join(usr.HomeDir, "go")}, nil
	}
	return gopaths, nil
}

// getGOPATH resolves GOPATH and returns the first entry, which is the one
// 'go get' uses for new packages. Callers that must accept a project located in
// any configured GOPATH should use getGOPATHs instead.
func getGOPATH() (string, error) {
	gopaths, err := getGOPATHs()
	if err != nil {
		return "", err
	}
	return gopaths[0], nil
}

// resolveSymlinks returns path with any symlinks in its existing prefix
// resolved. Unlike filepath.EvalSymlinks it tolerates paths that do not exist
// yet (e.g. a project directory about to be created) by resolving the longest
// existing ancestor and re-attaching the remaining, not-yet-created segments.
// This keeps path comparisons stable on systems where the working directory or
// GOPATH live behind symlinks (notably macOS, where /var -> /private/var, so
// os.Getwd and a configured GOPATH can otherwise disagree lexically).
func resolveSymlinks(path string) string {
	path = filepath.Clean(path)
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		return resolved
	}

	dir := path
	var rest []string
	for {
		parent := filepath.Dir(dir)
		if parent == dir {
			// reached the root without finding an existing ancestor
			return path
		}
		rest = append([]string{filepath.Base(dir)}, rest...)
		dir = parent
		if resolved, err := filepath.EvalSymlinks(dir); err == nil {
			return filepath.Join(append([]string{resolved}, rest...)...)
		}
	}
}
