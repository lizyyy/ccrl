package addon

import (
	"io/ioutil"
	"os"
	"path/filepath"
	"testing"
)

// TestInstall tests that Install copies addon files into the correct
// addons/ subdirectory derived from the import path, including cases where the
// last segment name appears earlier in the path (the bug that
// strings.Replace-based dest computation had).
func TestInstall(t *testing.T) {
	cases := []struct {
		name      string
		addonPath string
		// expected file path relative to pwd/addons/
		expectedRel string
	}{
		{
			name:        "no repeated segment",
			addonPath:   "github.com/bosssauce/fbscheduler",
			expectedRel: "github.com/bosssauce/fbscheduler/addon.go",
		},
		{
			name:        "last segment repeats earlier in path",
			addonPath:   "github.com/foo/bar/foo",
			expectedRel: "github.com/foo/bar/foo/addon.go",
		},
		{
			name:        "last segment equals first segment after host",
			addonPath:   "github.com/myaddon/sub/myaddon",
			expectedRel: "github.com/myaddon/sub/myaddon/addon.go",
		},
		{
			name:        "single level path",
			addonPath:   "example.com/addon",
			expectedRel: "example.com/addon/addon.go",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			gopathDir, err := ioutil.TempDir("", "ponzu-test-gopath")
			if err != nil {
				t.Fatal(err)
			}
			defer os.RemoveAll(gopathDir)

			pwdDir, err := ioutil.TempDir("", "ponzu-test-pwd")
			if err != nil {
				t.Fatal(err)
			}
			defer os.RemoveAll(pwdDir)

			// Create fake addon source in GOPATH
			srcDir := filepath.Join(gopathDir, "src", tc.addonPath)
			if err := os.MkdirAll(srcDir, os.ModeDir|os.ModePerm); err != nil {
				t.Fatal(err)
			}

			content := []byte("package " + filepath.Base(tc.addonPath) + "\n")
			if err := ioutil.WriteFile(filepath.Join(srcDir, "addon.go"), content, 0644); err != nil {
				t.Fatal(err)
			}

			// Also create a subdirectory with a file
			subDir := filepath.Join(srcDir, "subpkg")
			if err := os.MkdirAll(subDir, os.ModeDir|os.ModePerm); err != nil {
				t.Fatal(err)
			}
			subContent := []byte("package subpkg\n")
			if err := ioutil.WriteFile(filepath.Join(subDir, "sub.go"), subContent, 0644); err != nil {
				t.Fatal(err)
			}

			// Run Install
			if err := Install(gopathDir, tc.addonPath, pwdDir); err != nil {
				t.Fatalf("Install failed: %v", err)
			}

			// Check expected file exists
			expectedFile := filepath.Join(pwdDir, "addons", tc.expectedRel)
			if _, err := os.Stat(expectedFile); err != nil {
				t.Errorf("expected file %s to exist, got error: %v", expectedFile, err)
			}

			// Check subpackage file
			expectedSub := filepath.Join(pwdDir, "addons", filepath.Dir(tc.addonPath), filepath.Base(tc.addonPath), "subpkg", "sub.go")
			if _, err := os.Stat(expectedSub); err != nil {
				t.Errorf("expected subpackage file %s to exist, got error: %v", expectedSub, err)
			}

			// Verify the wrong path does NOT exist for the repeated-segment case
			if tc.name == "last segment repeats earlier in path" {
				// The old buggy code would have put files under addons/github.com/bar/foo/...
				wrongPath := filepath.Join(pwdDir, "addons", "github.com", "bar", "foo")
				if _, err := os.Stat(wrongPath); err == nil {
					t.Errorf("buggy path %s should NOT exist but does", wrongPath)
				}
			}
		})
	}
}

// TestReplicateAll verifies that ReplicateAll correctly copies a directory tree.
func TestReplicateAll(t *testing.T) {
	srcDir, err := ioutil.TempDir("", "ponzu-repl-src")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(srcDir)

	dstDir, err := ioutil.TempDir("", "ponzu-repl-dst")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dstDir)

	// Create source tree: srcDir/addon/{file.go, inner/file2.go}
	addonDir := filepath.Join(srcDir, "addon")
	innerDir := filepath.Join(addonDir, "inner")
	if err := os.MkdirAll(innerDir, os.ModeDir|os.ModePerm); err != nil {
		t.Fatal(err)
	}
	if err := ioutil.WriteFile(filepath.Join(addonDir, "file.go"), []byte("package addon\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := ioutil.WriteFile(filepath.Join(innerDir, "file2.go"), []byte("package inner\n"), 0644); err != nil {
		t.Fatal(err)
	}

	if err := ReplicateAll(addonDir, dstDir); err != nil {
		t.Fatalf("ReplicateAll failed: %v", err)
	}

	// dstDir should contain addon/file.go and addon/inner/file2.go
	if _, err := os.Stat(filepath.Join(dstDir, "addon", "file.go")); err != nil {
		t.Errorf("expected addon/file.go: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dstDir, "addon", "inner", "file2.go")); err != nil {
		t.Errorf("expected addon/inner/file2.go: %v", err)
	}
}
