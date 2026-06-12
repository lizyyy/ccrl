package addons

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDir(t *testing.T) {
	pwd := filepath.FromSlash("/proj")

	cases := []struct {
		importPath string
		want       string
	}{
		{
			importPath: "github.com/bosssauce/fbscheduler",
			want:       filepath.Join(pwd, "addons", "github.com", "bosssauce"),
		},
		{
			// the regression: the final element ("foo") also appears earlier
			// in the path, which the old strings.Replace logic mangled.
			importPath: "github.com/foo/bar/foo",
			want:       filepath.Join(pwd, "addons", "github.com", "foo", "bar"),
		},
		{
			// single-element import path: nothing to strip.
			importPath: "single",
			want:       filepath.Join(pwd, "addons"),
		},
	}

	for _, c := range cases {
		if got := Dir(pwd, c.importPath); got != c.want {
			t.Errorf("Dir(_, %q) = %q, want %q", c.importPath, got, c.want)
		}
	}
}

// TestReplicateLandsInCorrectDir exercises the full derive-then-copy flow used
// by `ponzu add`, but against a throwaway $GOPATH built in a temp directory so
// the test needs no network access. It verifies that an addon's files end up at
// ./addons/<full import path>, including the case that previously broke: an
// import path whose final element repeats earlier in the path.
func TestReplicateLandsInCorrectDir(t *testing.T) {
	cases := []struct {
		name       string
		importPath string
		files      []string // paths relative to the addon's root dir
	}{
		{
			name:       "simple import path",
			importPath: "github.com/bosssauce/fbscheduler",
			files:      []string{"fbscheduler.go", "README.md"},
		},
		{
			name:       "final element repeats earlier in path",
			importPath: "github.com/foo/bar/foo",
			files:      []string{"foo.go", filepath.Join("sub", "util.go")},
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			gopath := t.TempDir()
			pwd := t.TempDir()

			// Build a fake "downloaded" addon under $GOPATH/src/<importPath>.
			srcRoot := filepath.Join(gopath, "src", filepath.FromSlash(c.importPath))
			for _, f := range c.files {
				writeFile(t, filepath.Join(srcRoot, f), c.importPath+"/"+f)
			}

			// Copy it into the project's ./addons directory, exactly as
			// getAddon does once the download flow has run.
			if err := Replicate(srcRoot, Dir(pwd, c.importPath)); err != nil {
				t.Fatalf("Replicate: %v", err)
			}

			// Every file must appear under addons/<full import path>/... with
			// its contents intact.
			wantRoot := filepath.Join(pwd, "addons", filepath.FromSlash(c.importPath))
			for _, f := range c.files {
				got := filepath.Join(wantRoot, f)
				b, err := os.ReadFile(got)
				if err != nil {
					t.Fatalf("expected copied file at %s: %v", got, err)
				}
				if string(b) != c.importPath+"/"+f {
					t.Errorf("content mismatch at %s: got %q", got, b)
				}
			}

			// Guard against the original bug: nothing should be copied to any
			// location outside addons/<import path>.
			addonsRoot := filepath.Join(pwd, "addons")
			err := filepath.Walk(addonsRoot, func(path string, info os.FileInfo, err error) error {
				if err != nil {
					return err
				}
				if info.IsDir() {
					return nil
				}
				if !strings.HasPrefix(path, wantRoot+string(filepath.Separator)) {
					t.Errorf("file copied to wrong location: %s (want it under %s)", path, wantRoot)
				}
				return nil
			})
			if err != nil {
				t.Fatalf("walking %s: %v", addonsRoot, err)
			}
		})
	}
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}
