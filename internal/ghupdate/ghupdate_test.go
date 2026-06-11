package ghupdate

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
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

// createTarGz builds a tar.gz archive in memory and writes it to disk.
// Each entry is defined by a name, mode, and content string.
func createTarGz(t *testing.T, destPath string, entries []tarEntry) {
	t.Helper()
	var buf bytes.Buffer
	gw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gw)

	for _, e := range entries {
		hdr := &tar.Header{
			Name:     e.name,
			Mode:     int64(e.mode),
			Size:     int64(len(e.content)),
			Typeflag: e.typeflag,
		}
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatalf("WriteHeader(%s): %v", e.name, err)
		}
		if e.typeflag == tar.TypeReg {
			if _, err := tw.Write([]byte(e.content)); err != nil {
				t.Fatalf("Write(%s): %v", e.name, err)
			}
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatalf("tar close: %v", err)
	}
	if err := gw.Close(); err != nil {
		t.Fatalf("gzip close: %v", err)
	}
	if err := os.WriteFile(destPath, buf.Bytes(), 0644); err != nil {
		t.Fatalf("write archive: %v", err)
	}
}

type tarEntry struct {
	name     string
	mode     os.FileMode
	typeflag byte
	content  string
}

func TestExtractTarGzPreservesPermissions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix file permissions not supported on Windows")
	}

	testDir := t.TempDir()
	archivePath := filepath.Join(testDir, "test.tar.gz")
	extractDir := filepath.Join(testDir, "out")

	entries := []tarEntry{
		{name: "bin/", mode: 0755, typeflag: tar.TypeDir},
		{name: "bin/beszel", mode: 0755, typeflag: tar.TypeReg, content: "#!/bin/sh\necho hello\n"},
		{name: "README.txt", mode: 0644, typeflag: tar.TypeReg, content: "readme"},
	}
	createTarGz(t, archivePath, entries)

	if err := extract(archivePath, extractDir); err != nil {
		t.Fatalf("extract: %v", err)
	}

	// Verify executable permission on the binary
	info, err := os.Stat(filepath.Join(extractDir, "bin", "beszel"))
	if err != nil {
		t.Fatalf("stat beszel: %v", err)
	}
	if info.Mode().Perm()&0111 == 0 {
		t.Errorf("beszel has no executable bits: %v", info.Mode().Perm())
	}
	if got := info.Mode().Perm(); got != 0755 {
		t.Errorf("beszel perm = %04o, want 0755", got)
	}

	// Verify regular file keeps its mode
	info, err = os.Stat(filepath.Join(extractDir, "README.txt"))
	if err != nil {
		t.Fatalf("stat README.txt: %v", err)
	}
	if got := info.Mode().Perm(); got != 0644 {
		t.Errorf("README.txt perm = %04o, want 0644", got)
	}
}

func TestExtractTarGzPathTraversal(t *testing.T) {
	testDir := t.TempDir()
	archivePath := filepath.Join(testDir, "evil.tar.gz")
	extractDir := filepath.Join(testDir, "out")

	entries := []tarEntry{
		{name: "../../../etc/passwd", mode: 0644, typeflag: tar.TypeReg, content: "pwned"},
	}
	createTarGz(t, archivePath, entries)

	if err := extract(archivePath, extractDir); err == nil {
		t.Fatal("expected path traversal error, got nil")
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
