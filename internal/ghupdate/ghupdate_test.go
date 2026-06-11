package ghupdate

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestReleaseFindAssetBySuffix(t *testing.T) {
	r := release{
		Assets: []*releaseAsset{
			{Name: "test1.zip", Id: 1},
			{Name: "test2.zip", Id: 2},
			{Name: "test22.zip", Id: 22},
			{Name: "test3.zip", Id: 3},
		},
	}

	asset, err := r.findAssetBySuffix("2.zip")
	if err != nil {
		t.Fatalf("Expected nil, got err: %v", err)
	}

	if asset.Id != 2 {
		t.Fatalf("Expected asset with id %d, got %v", 2, asset)
	}
}

func TestExtractFailure(t *testing.T) {
	testDir := t.TempDir()

	// Test with missing zip file
	missingZipPath := filepath.Join(testDir, "missing_test.zip")
	extractedPath := filepath.Join(testDir, "zip_extract")

	if err := extract(missingZipPath, extractedPath); err == nil {
		t.Fatal("Expected Extract to fail due to missing zip file")
	}

	// Test with missing tar.gz file
	missingTarPath := filepath.Join(testDir, "missing_test.tar.gz")

	if err := extract(missingTarPath, extractedPath); err == nil {
		t.Fatal("Expected Extract to fail due to missing tar.gz file")
	}
}

// buildTarGz creates a tar.gz archive in memory from the given entries.
func buildTarGz(t *testing.T, entries []tarEntry) string {
	t.Helper()
	var buf bytes.Buffer
	gw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gw)

	for _, e := range entries {
		hdr := &tar.Header{
			Name: e.name,
			Mode: int64(e.mode),
			Size: int64(len(e.body)),
		}
		if e.isDir {
			hdr.Typeflag = tar.TypeDir
		} else {
			hdr.Typeflag = tar.TypeReg
		}
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatalf("WriteHeader(%s): %v", e.name, err)
		}
		if !e.isDir {
			if _, err := io.Copy(tw, bytes.NewReader(e.body)); err != nil {
				t.Fatalf("Write(%s): %v", e.name, err)
			}
		}
	}

	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gw.Close(); err != nil {
		t.Fatal(err)
	}

	f, err := os.CreateTemp(t.TempDir(), "archive-*.tar.gz")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Write(buf.Bytes()); err != nil {
		f.Close()
		t.Fatal(err)
	}
	f.Close()
	return f.Name()
}

type tarEntry struct {
	name  string
	mode  os.FileMode
	body  []byte
	isDir bool
}

func TestExtractTarGzPreservesPermissions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("skipping permission test on windows")
	}

	entries := []tarEntry{
		{name: "beszel-agent", mode: 0755, body: []byte("#!/bin/sh\necho agent")},
		{name: "README.md", mode: 0644, body: []byte("# readme")},
		{name: "subdir/", mode: 0755, isDir: true},
		{name: "subdir/helper", mode: 0700, body: []byte("helper")},
	}

	archivePath := buildTarGz(t, entries)
	destDir := t.TempDir()

	if err := extractTarGz(archivePath, destDir); err != nil {
		t.Fatalf("extractTarGz failed: %v", err)
	}

	tests := []struct {
		path string
		want os.FileMode
	}{
		{"beszel-agent", 0755},
		{"README.md", 0644},
		{"subdir/helper", 0700},
	}

	for _, tt := range tests {
		info, err := os.Stat(filepath.Join(destDir, tt.path))
		if err != nil {
			t.Fatalf("stat %s: %v", tt.path, err)
		}
		got := info.Mode().Perm()
		if got != tt.want {
			t.Errorf("%s: got mode %04o, want %04o", tt.path, got, tt.want)
		}
	}
}

func TestExtractTarGzRejectsPathTraversal(t *testing.T) {
	entries := []tarEntry{
		{name: "../escape.sh", mode: 0755, body: []byte("pwned")},
	}

	archivePath := buildTarGz(t, entries)
	destDir := t.TempDir()

	err := extractTarGz(archivePath, destDir)
	if err == nil {
		t.Fatal("expected error for path traversal, got nil")
	}
}
