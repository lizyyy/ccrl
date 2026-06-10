package repo

import (
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/minio/sha256-simd"
)

// setUmask sets the process umask and returns a cleanup function that restores it.
func setUmask(mask int) func() {
	old := syscall.Umask(mask)
	return func() { syscall.Umask(old) }
}

func TestCreateRepoPermissions(t *testing.T) {
	tests := []struct {
		name        string
		groupAccess bool
		wantDir     os.FileMode
	}{
		{"default private", false, 0700},
		{"group accessible", true, 0770},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Set restrictive umask to verify that chmod overrides it
			cleanup := setUmask(0077)
			defer cleanup()

			dir := t.TempDir()
			repoPath := filepath.Join(dir, "repo")

			h, err := New(repoPath, Options{GroupAccessible: tt.groupAccess})
			if err != nil {
				t.Fatal(err)
			}

			req := httptest.NewRequest("POST", "/?create=true", nil)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)

			if rec.Code != http.StatusOK {
				t.Fatalf("createRepo returned status %d", rec.Code)
			}

			// Check repo root directory
			checkPerm(t, repoPath, tt.wantDir, true)

			// Check object type subdirectories
			for _, ot := range ObjectTypes {
				checkPerm(t, filepath.Join(repoPath, ot), tt.wantDir, true)
			}

			// Check data shard subdirectories
			for i := 0; i < 256; i += 37 { // sample a few
				checkPerm(t, filepath.Join(repoPath, "data", padHex(i)), tt.wantDir, true)
			}
		})
	}
}

func TestConfigPermissions(t *testing.T) {
	tests := []struct {
		name        string
		groupAccess bool
		wantFile    os.FileMode
	}{
		{"default private", false, 0600},
		{"group accessible", true, 0660},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cleanup := setUmask(0077)
			defer cleanup()

			dir := t.TempDir()
			repoPath := filepath.Join(dir, "repo")

			h, err := New(repoPath, Options{GroupAccessible: tt.groupAccess})
			if err != nil {
				t.Fatal(err)
			}

			// Create repo first
			req := httptest.NewRequest("POST", "/?create=true", nil)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatalf("createRepo returned status %d", rec.Code)
			}

			// Save config
			req = httptest.NewRequest("POST", "/config", strings.NewReader("test-config-data"))
			rec = httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatalf("saveConfig returned status %d", rec.Code)
			}

			checkPerm(t, filepath.Join(repoPath, "config"), tt.wantFile, false)
		})
	}
}

func TestBlobPermissions(t *testing.T) {
	tests := []struct {
		name        string
		groupAccess bool
		wantFile    os.FileMode
		wantDir     os.FileMode
	}{
		{"default private", false, 0600, 0700},
		{"group accessible", true, 0660, 0770},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cleanup := setUmask(0077)
			defer cleanup()

			dir := t.TempDir()
			repoPath := filepath.Join(dir, "repo")

			h, err := New(repoPath, Options{GroupAccessible: tt.groupAccess})
			if err != nil {
				t.Fatal(err)
			}

			// Create repo
			req := httptest.NewRequest("POST", "/?create=true", nil)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatalf("createRepo returned status %d", rec.Code)
			}

			// Create a blob
			data := "test blob data for permissions check"
			hash := sha256.Sum256([]byte(data))
			blobID := hex.EncodeToString(hash[:])

			req = httptest.NewRequest("POST", "/data/"+blobID, strings.NewReader(data))
			rec = httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatalf("saveBlob returned status %d", rec.Code)
			}

			// Check blob file permissions
			blobPath := filepath.Join(repoPath, "data", blobID[:2], blobID)
			checkPerm(t, blobPath, tt.wantFile, false)

			// Check the data shard directory (created via MkdirAll fallback path)
			checkPerm(t, filepath.Join(repoPath, "data", blobID[:2]), tt.wantDir, true)
		})
	}
}

func TestBlobPermissionsMissingDir(t *testing.T) {
	// Test the saveBlob path where the data shard directory doesn't exist yet
	// and is created via MkdirAll fallback.
	tests := []struct {
		name        string
		groupAccess bool
		wantDir     os.FileMode
		wantFile    os.FileMode
	}{
		{"default private", false, 0700, 0600},
		{"group accessible", true, 0770, 0660},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cleanup := setUmask(0077)
			defer cleanup()

			dir := t.TempDir()
			repoPath := filepath.Join(dir, "repo")

			h, err := New(repoPath, Options{GroupAccessible: tt.groupAccess})
			if err != nil {
				t.Fatal(err)
			}

			// Create repo directories
			req := httptest.NewRequest("POST", "/?create=true", nil)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatalf("createRepo returned status %d", rec.Code)
			}

			// Remove a data shard directory to trigger the MkdirAll fallback
			data := "blob data for missing dir test"
			hash := sha256.Sum256([]byte(data))
			blobID := hex.EncodeToString(hash[:])
			shardDir := filepath.Join(repoPath, "data", blobID[:2])
			if err := os.RemoveAll(shardDir); err != nil {
				t.Fatal(err)
			}

			// Save blob - this should recreate the shard directory
			req = httptest.NewRequest("POST", "/data/"+blobID, strings.NewReader(data))
			rec = httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatalf("saveBlob returned status %d", rec.Code)
			}

			// Check shard directory permissions
			checkPerm(t, shardDir, tt.wantDir, true)

			// Check blob file permissions
			checkPerm(t, filepath.Join(shardDir, blobID), tt.wantFile, false)
		})
	}
}

func checkPerm(t *testing.T, path string, want os.FileMode, isDir bool) {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat %s: %v", path, err)
	}
	got := info.Mode().Perm()
	if got != want {
		t.Errorf("%s: got permissions %04o, want %04o", path, got, want)
	}
	if isDir && !info.IsDir() {
		t.Errorf("%s: expected directory", path)
	}
}

func padHex(i int) string {
	s := hex.EncodeToString([]byte{byte(i)})
	if len(s) < 2 {
		s = "0" + s
	}
	return s
}


