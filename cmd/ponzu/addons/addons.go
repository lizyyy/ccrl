// Package addons holds the filesystem helpers used by the `ponzu add` command
// to place a downloaded addon into a Ponzu project's local ./addons directory.
package addons

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// Dir returns the destination directory, inside the project's ./addons folder,
// into which an addon's directory tree should be copied. pwd is the Ponzu
// project root and importPath is the addon's Go import path (for example
// "github.com/bosssauce/fbscheduler").
//
// The final element of importPath (the addon's own name) is stripped here
// because Replicate re-creates that element when it copies the source tree, so
// the addon ends up at addons/<full import path>.
//
// filepath.Dir is used so that only the trailing element is removed. An earlier
// implementation used strings.Replace to delete the addon name, which removed
// the *first* occurrence of that name and therefore produced the wrong target
// directory whenever the final element also appeared earlier in the import path
// (for example "github.com/foo/bar/foo").
func Dir(pwd, importPath string) string {
	return filepath.Join(pwd, "addons", filepath.Dir(importPath))
}

// Replicate copies the entire directory tree rooted at src into dst. This is
// distinct from a move in that the files are copied, not relocated, since the
// addon also needs to remain in $GOPATH/src for IDE auto-import and code
// completion.
//
// The final element of src is preserved as a subdirectory of dst, i.e.
// Replicate("/go/src/x/y/z", "/proj/addons/x/y") populates "/proj/addons/x/y/z".
//
// Thanks to @markc of Stack Overflow for the copyFile and copyFileContents
// functions.
func Replicate(src, dst string) error {
	return filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		sep := string(filepath.Separator)

		// base == src's parent directory + trailing separator, so that the
		// final element of src is retained when reconstructing the target.
		parts := strings.Split(src, sep)
		base := strings.Join(parts[:len(parts)-1], sep)
		base += sep

		target := filepath.Join(dst, path[len(base):])

		// if it's a directory, make the matching dir in dst
		if info.IsDir() {
			return os.MkdirAll(target, os.ModeDir|os.ModePerm)
		}

		// if it's a file, copy it into the matching dir of dst
		return copyFile(path, target)
	})
}

// copyFile copies a file from src to dst. If src and dst files exist, and are
// the same, then return success. Otherwise, attempt to create a hard link
// between the two files. If that fails, copy the file contents from src to dst.
func copyFile(src, dst string) (err error) {
	sfi, err := os.Stat(src)
	if err != nil {
		return
	}
	if !sfi.Mode().IsRegular() {
		// cannot copy non-regular files (e.g., directories,
		// symlinks, devices, etc.)
		return fmt.Errorf("CopyFile: non-regular source file %s (%q)", sfi.Name(), sfi.Mode().String())
	}
	dfi, err := os.Stat(dst)
	if err != nil {
		if !os.IsNotExist(err) {
			return
		}
	} else {
		if !(dfi.Mode().IsRegular()) {
			return fmt.Errorf("CopyFile: non-regular destination file %s (%q)", dfi.Name(), dfi.Mode().String())
		}
		if os.SameFile(sfi, dfi) {
			return
		}
	}
	if err = os.Link(src, dst); err == nil {
		return
	}
	err = copyFileContents(src, dst)
	return
}

// copyFileContents copies the contents of the file named src to the file named
// by dst. The file will be created if it does not already exist. If the
// destination file exists, all its contents will be replaced by the contents
// of the source file.
func copyFileContents(src, dst string) (err error) {
	in, err := os.Open(src)
	if err != nil {
		return
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return
	}
	defer func() {
		cerr := out.Close()
		if err == nil {
			err = cerr
		}
	}()
	if _, err = io.Copy(out, in); err != nil {
		return
	}
	err = out.Sync()
	return
}
