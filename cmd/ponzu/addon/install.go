// Package addon contains the logic for installing Ponzu addons from a GOPATH
// source tree into a project's addons/ directory.
package addon

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// Install copies the addon located at gopath/src/addonPath into pwd/addons/<dir(addonPath)>.
// gopath is the resolved GOPATH root, addonPath is the Go import path of the
// addon, and pwd is the project root directory.
func Install(gopath, addonPath, pwd string) error {
	src := filepath.Join(gopath, "src", addonPath)
	dest := filepath.Join(pwd, "addons", filepath.Dir(addonPath))

	if err := ReplicateAll(src, dest); err != nil {
		return fmt.Errorf("Ponzu add failed.\n%v", err)
	}
	return nil
}

// ReplicateAll walks src and copies every file and directory into dst,
// preserving the directory structure relative to src's parent.
// This is distinct from move-based copy helpers since addon files must
// remain in $GOPATH/src.
func ReplicateAll(src, dst string) error {
	err := filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		sep := string(filepath.Separator)

		// base == the parent of src + separator
		parts := strings.Split(src, sep)
		base := strings.Join(parts[:len(parts)-1], sep)
		base += sep

		target := filepath.Join(dst, path[len(base):])

		if info.IsDir() {
			return os.MkdirAll(target, os.ModeDir|os.ModePerm)
		}
		return CopyFile(path, target)
	})
	if err != nil {
		return err
	}
	return nil
}

// CopyFile copies a single file from src to dst. If src and dst are the same
// file, it is a no-op. Otherwise it first attempts a hard link and falls back
// to a full content copy.
func CopyFile(src, dst string) (err error) {
	sfi, err := os.Stat(src)
	if err != nil {
		return
	}
	if !sfi.Mode().IsRegular() {
		return fmt.Errorf("CopyFile: non-regular source file %s (%q)", sfi.Name(), sfi.Mode().String())
	}
	dfi, err := os.Stat(dst)
	if err != nil {
		if !os.IsNotExist(err) {
			return
		}
	} else {
		if !dfi.Mode().IsRegular() {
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
