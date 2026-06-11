package services

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mudler/LocalAGI/core/action"
	"github.com/mudler/LocalAGI/core/types"
)

const validGoSource = `
func Run(config map[string]interface{}) (string, map[string]interface{}, error) {
	return "ok", map[string]interface{}{}, nil
}

func Definition() map[string][]string {
	return map[string][]string{}
}

func RequiredFields() []string { return nil }
`

// ---------- directory-level validation tests --------------------------------

func TestValidateCustomActionsDir_DirectoryNotFound(t *testing.T) {
	_, err := ValidateCustomActionsDir("/no/such/directory/ever")
	if err == nil {
		t.Fatal("expected error for missing directory, got nil")
	}
	if !strings.Contains(err.Error(), "cannot read") {
		t.Fatalf("error should mention read failure, got: %v", err)
	}
}

func TestValidateCustomActionsDir_EmptyDirectory(t *testing.T) {
	dir := t.TempDir()
	actions, err := ValidateCustomActionsDir(dir)
	if err != nil {
		t.Fatalf("unexpected error on empty dir: %v", err)
	}
	if len(actions) != 0 {
		t.Fatalf("expected 0 actions, got %d", len(actions))
	}
}

func TestValidateCustomActionsDir_EmptyConfiguredPath(t *testing.T) {
	_, err := ValidateCustomActionsDir("")
	if err == nil {
		t.Fatal("expected error for empty directory path")
	}
}

func TestValidateCustomActionsDir_SyntaxError(t *testing.T) {
	dir := t.TempDir()

	badCode := `
func Run(config map[string]interface{}) (string, map[string]interface{}, error {
	return "", nil, nil
}
func Definition() map[string][]string { return nil }
func RequiredFields() []string { return nil }
`
	mustWriteFile(t, dir, "broken.go", badCode)

	_, err := ValidateCustomActionsDir(dir)
	if err == nil {
		t.Fatal("expected validation error for syntax-error file, got nil")
	}
	if !strings.Contains(err.Error(), "syntax error") {
		t.Fatalf("error should mention 'syntax error', got: %v", err)
	}
}

func TestValidateCustomActionsDir_MissingRequiredFunction(t *testing.T) {
	dir := t.TempDir()

	// Missing RequiredFields().
	incompleteCode := `
func Run(config map[string]interface{}) (string, map[string]interface{}, error) {
	return "ok", map[string]interface{}{}, nil
}
func Definition() map[string][]string { return map[string][]string{} }
`
	mustWriteFile(t, dir, "incomplete.go", incompleteCode)

	_, err := ValidateCustomActionsDir(dir)
	if err == nil {
		t.Fatal("expected validation error for missing RequiredFields")
	}
	if !strings.Contains(err.Error(), "RequiredFields") {
		t.Fatalf("error should mention RequiredFields, got: %v", err)
	}
}

func TestValidateCustomActionsDir_Success(t *testing.T) {
	dir := t.TempDir()

	mustWriteFile(t, dir, "greet.go", validGoSource)
	// A non-.go file must be silently ignored.
	mustWriteFile(t, dir, "README.md", "# ignore me")

	actions, err := ValidateCustomActionsDir(dir)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(actions) != 1 {
		t.Fatalf("expected 1 action, got %d", len(actions))
	}
	if name := actions[0].Definition().Name.String(); name != "greet" {
		t.Fatalf("expected action name 'greet', got %q", name)
	}
}

func TestValidateCustomActionsDir_MultipleValidFiles(t *testing.T) {
	dir := t.TempDir()
	mustWriteFile(t, dir, "alpha.go", validGoSource)
	mustWriteFile(t, dir, "beta.go", validGoSource)

	actions, err := ValidateCustomActionsDir(dir)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(actions) != 2 {
		t.Fatalf("expected 2 actions, got %d", len(actions))
	}

	names := map[string]bool{}
	for _, a := range actions {
		names[a.Definition().Name.String()] = true
	}
	if !names["alpha"] || !names["beta"] {
		t.Fatalf("expected alpha and beta, got %v", names)
	}
}

// ---------- duplicate-name guard (unit-level) -------------------------------
//
// The duplicate guard in ValidateCustomActionsDir keys on Definition().Name,
// which is derived from the filename.  Since a real filesystem cannot have two
// files with the same name, the guard is tested here at the unit level by
// building action slices that simulate what the directory scanner would produce
// if two files somehow resolved to the same action name.

func TestValidateNoDuplicateNames_Duplicate(t *testing.T) {
	a1 := mustBuildCustomAction(t, "hello", validGoSource)
	a2 := mustBuildCustomAction(t, "hello", validGoSource)

	err := validateNoDuplicateNames(
		[]types.Action{a1, a2},
		[]string{"hello.go", "hello_copy.go"},
	)
	if err == nil {
		t.Fatal("expected duplicate-name error, got nil")
	}
	if !strings.Contains(err.Error(), "duplicate action name") {
		t.Fatalf("error should mention 'duplicate action name', got: %v", err)
	}
}

func TestValidateNoDuplicateNames_NoDuplicates(t *testing.T) {
	a1 := mustBuildCustomAction(t, "alpha", validGoSource)
	a2 := mustBuildCustomAction(t, "beta", validGoSource)

	err := validateNoDuplicateNames(
		[]types.Action{a1, a2},
		[]string{"alpha.go", "beta.go"},
	)
	if err != nil {
		t.Fatalf("unexpected error with distinct names: %v", err)
	}
}

func TestValidateNoDuplicateNames_Empty(t *testing.T) {
	err := validateNoDuplicateNames(nil, nil)
	if err != nil {
		t.Fatalf("unexpected error for empty list: %v", err)
	}
}

// ---------- reload integration test -----------------------------------------
//
// Verify that after a successful ValidateCustomActionsDir the returned actions
// can be used to replace an agent's actions (the "reload" half of the feature).
// This also confirms that re-validation picks up file changes.

func TestReloadCustomActions_Integration(t *testing.T) {
	dir := t.TempDir()
	mustWriteFile(t, dir, "ping.go", validGoSource)

	// First validation.
	actions, err := ValidateCustomActionsDir(dir)
	if err != nil {
		t.Fatalf("validation failed: %v", err)
	}
	if len(actions) != 1 {
		t.Fatalf("expected 1 action, got %d", len(actions))
	}
	if name := actions[0].Definition().Name.String(); name != "ping" {
		t.Fatalf("expected 'ping', got %q", name)
	}

	// Simulate a "reload": update the file and add a new one.
	updatedCode := `
func Run(config map[string]interface{}) (string, map[string]interface{}, error) {
	return "pong", map[string]interface{}{}, nil
}
func Definition() map[string][]string {
	return map[string][]string{"target": {"string", "Who to ping"}}
}
func RequiredFields() []string { return []string{"target"} }
`
	mustWriteFile(t, dir, "ping.go", updatedCode)
	mustWriteFile(t, dir, "echo.go", validGoSource)

	// Re-validate (this is what the handler does on reload).
	actions2, err := ValidateCustomActionsDir(dir)
	if err != nil {
		t.Fatalf("re-validation failed: %v", err)
	}
	if len(actions2) != 2 {
		t.Fatalf("expected 2 actions after reload, got %d", len(actions2))
	}

	// Verify the updated definition is visible.
	for _, a := range actions2 {
		if a.Definition().Name.String() == "ping" {
			if _, ok := a.Definition().Properties["target"]; !ok {
				t.Fatal("expected 'target' property in updated ping action")
			}
		}
	}
}

// ---------- helpers ---------------------------------------------------------

func mustWriteFile(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func mustBuildCustomAction(t *testing.T, name, code string) types.Action {
	t.Helper()
	a, err := action.NewCustom(map[string]string{
		"name":        name,
		"code":        code,
		"description": "",
		"unsafe":      "false",
	}, "")
	if err != nil {
		t.Fatalf("failed to build custom action %q: %v", name, err)
	}
	return a
}
