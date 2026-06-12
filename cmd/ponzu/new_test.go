package main

import (
	"os"
	"path/filepath"
	"testing"
)

// mkdirs creates each directory (and parents), failing the test on error.
func mkdirs(t *testing.T, dirs ...string) {
	t.Helper()
	for _, d := range dirs {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatalf("could not create %s: %s", d, err)
		}
	}
}

// evalExisting returns the symlink-resolved form of an existing directory.
func evalExisting(t *testing.T, dir string) string {
	t.Helper()
	resolved, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatalf("could not resolve %s: %s", dir, err)
	}
	return resolved
}

// evalChild resolves an existing parent and joins not-yet-created children onto
// it, mirroring how name2path normalizes a path whose leaf does not exist yet.
func evalChild(t *testing.T, parent string, child ...string) string {
	t.Helper()
	return filepath.Join(append([]string{evalExisting(t, parent)}, child...)...)
}

func isNil(e error) bool    { return e == nil }
func isNonNil(e error) bool { return e != nil }

// TestNewName2Path exercises project-path resolution and validation across the
// GOPATH layouts that historically broke: a single GOPATH, multiple GOPATHs,
// the current directory already inside a GOPATH/src, absolute paths, and a
// GOPATH reached through a symlink. Every case builds its own throwaway tree
// under t.TempDir, so no committed fixtures are required.
func TestNewName2Path(t *testing.T) {
	sep := string(os.PathListSeparator)

	// withEnv saves and restores GOPATH and the working directory so subtests
	// cannot leak state into one another. The restore runs before t.TempDir's
	// own cleanup (defers run before t.Cleanup callbacks), so the working
	// directory is moved out of a temp dir before that dir is removed.
	withEnv := func(t *testing.T, gopath, wd string) {
		t.Helper()
		savedGOPATH := os.Getenv("GOPATH")
		savedWD, err := os.Getwd()
		if err != nil {
			t.Fatalf("could not read working directory: %s", err)
		}
		t.Cleanup(func() {
			os.Setenv("GOPATH", savedGOPATH)
			os.Chdir(savedWD)
		})
		if err := os.Setenv("GOPATH", gopath); err != nil {
			t.Fatalf("could not set GOPATH: %s", err)
		}
		if wd != "" {
			if err := os.Chdir(wd); err != nil {
				t.Fatalf("could not chdir to %s: %s", wd, err)
			}
		}
	}

	t.Run("current dir inside gopath/src (exists)", func(t *testing.T) {
		gp := t.TempDir()
		proj := filepath.Join(gp, "src", "existing")
		mkdirs(t, proj)
		withEnv(t, gp, proj)

		got, err := name2path(".")
		if want := evalExisting(t, proj); got != want {
			t.Errorf("got '%s', want '%s'", got, want)
		}
		if !os.IsExist(err) {
			t.Errorf("got error '%v', want os.ErrExist", err)
		}
	})

	t.Run("relative import path (non-existing)", func(t *testing.T) {
		gp := t.TempDir()
		mkdirs(t, filepath.Join(gp, "src"))
		withEnv(t, gp, gp)

		got, err := name2path("non-existing")
		if want := evalChild(t, filepath.Join(gp, "src"), "non-existing"); got != want {
			t.Errorf("got '%s', want '%s'", got, want)
		}
		if !isNil(err) {
			t.Errorf("got error '%v', want nil", err)
		}
	})

	t.Run("current dir is gopath/src itself", func(t *testing.T) {
		gp := t.TempDir()
		gosrc := filepath.Join(gp, "src")
		mkdirs(t, gosrc)
		withEnv(t, gp, gosrc)

		got, err := name2path(".")
		if got != "" {
			t.Errorf("got '%s', want ''", got)
		}
		if !isNonNil(err) {
			t.Errorf("expected an error, got nil")
		}
	})

	t.Run("current dir above gopath/src", func(t *testing.T) {
		gp := t.TempDir()
		mkdirs(t, filepath.Join(gp, "src"))
		withEnv(t, gp, gp) // gp is the parent of gp/src

		got, err := name2path(".")
		if got != "" {
			t.Errorf("got '%s', want ''", got)
		}
		if !isNonNil(err) {
			t.Errorf("expected an error, got nil")
		}
	})

	t.Run("multiple GOPATHs, cwd in secondary", func(t *testing.T) {
		gp1 := t.TempDir()
		gp2 := t.TempDir()
		proj := filepath.Join(gp2, "src", "proj")
		mkdirs(t, filepath.Join(gp1, "src"), proj)
		withEnv(t, gp1+sep+gp2, proj)

		got, err := name2path(".")
		if want := evalExisting(t, proj); got != want {
			t.Errorf("got '%s', want '%s'", got, want)
		}
		if !os.IsExist(err) {
			t.Errorf("got error '%v', want os.ErrExist", err)
		}
	})

	t.Run("multiple GOPATHs, relative path uses primary", func(t *testing.T) {
		gp1 := t.TempDir()
		gp2 := t.TempDir()
		mkdirs(t, filepath.Join(gp1, "src"), filepath.Join(gp2, "src"))
		withEnv(t, gp1+sep+gp2, filepath.Join(gp2, "src"))

		got, err := name2path(filepath.Join("github.com", "u", "p"))
		if want := evalChild(t, filepath.Join(gp1, "src"), "github.com", "u", "p"); got != want {
			t.Errorf("got '%s', want '%s'", got, want)
		}
		if !isNil(err) {
			t.Errorf("got error '%v', want nil", err)
		}
	})

	t.Run("absolute path inside gopath/src (non-existing)", func(t *testing.T) {
		gp := t.TempDir()
		mkdirs(t, filepath.Join(gp, "src"))
		withEnv(t, gp, "")

		abs := filepath.Join(gp, "src", "github.com", "u", "proj")
		got, err := name2path(abs)
		if want := evalChild(t, filepath.Join(gp, "src"), "github.com", "u", "proj"); got != want {
			t.Errorf("got '%s', want '%s'", got, want)
		}
		if !isNil(err) {
			t.Errorf("got error '%v', want nil", err)
		}
	})

	t.Run("absolute path inside gopath/src (exists)", func(t *testing.T) {
		gp := t.TempDir()
		abs := filepath.Join(gp, "src", "github.com", "u", "exists")
		mkdirs(t, abs)
		withEnv(t, gp, "")

		got, err := name2path(abs)
		if want := evalExisting(t, abs); got != want {
			t.Errorf("got '%s', want '%s'", got, want)
		}
		if !os.IsExist(err) {
			t.Errorf("got error '%v', want os.ErrExist", err)
		}
	})

	t.Run("absolute path outside all gopaths", func(t *testing.T) {
		gp := t.TempDir()
		mkdirs(t, filepath.Join(gp, "src"))
		outside := t.TempDir() // not under gp
		withEnv(t, gp, "")

		got, err := name2path(outside)
		if got != "" {
			t.Errorf("got '%s', want ''", got)
		}
		if !isNonNil(err) {
			t.Errorf("expected an error, got nil")
		}
	})

	t.Run("symlinked GOPATH is accepted", func(t *testing.T) {
		real := t.TempDir()
		proj := filepath.Join(real, "src", "proj")
		mkdirs(t, proj)

		link := filepath.Join(t.TempDir(), "golink")
		if err := os.Symlink(real, link); err != nil {
			t.Skipf("symlinks unsupported on this platform: %s", err)
		}

		// GOPATH points through the symlink while the working directory is the
		// real path; before symlink resolution these compared as "outside".
		withEnv(t, link, proj)

		got, err := name2path(".")
		if want := evalExisting(t, proj); got != want {
			t.Errorf("got '%s', want '%s'", got, want)
		}
		if !os.IsExist(err) {
			t.Errorf("got error '%v', want os.ErrExist", err)
		}
	})
}
