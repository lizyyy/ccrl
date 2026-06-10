package config

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ---------------------------------------------------------------------------
// readSecretFile
// ---------------------------------------------------------------------------

func TestReadSecretFile_TrailingNewline(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "secret")

	tests := []struct {
		name string
		raw  string
		want string
	}{
		{"unix newline", "s3cret\n", "s3cret"},
		{"crlf", "s3cret\r\n", "s3cret"},
		{"multiple newlines", "s3cret\n\n\n", "s3cret"},
		{"mixed trailing", "s3cret\r\n\n\r", "s3cret"},
		{"no trailing newline", "s3cret", "s3cret"},
		{"empty file", "", ""},
		{"only newline", "\n", ""},
		{"leading spaces preserved", "  s3cret\n", "  s3cret"},
		{"trailing spaces preserved", "s3cret  \n", "s3cret  "},
		{"inner newlines preserved", "line1\nline2\n", "line1\nline2"},
		{"dsn with params", "postgres://user:pass@host/db?sslmode=disable\n", "postgres://user:pass@host/db?sslmode=disable"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			require.NoError(t, os.WriteFile(p, []byte(tc.raw), 0o600))
			got, err := readSecretFile(p)
			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestReadSecretFile_MissingFile(t *testing.T) {
	_, err := readSecretFile(filepath.Join(t.TempDir(), "does-not-exist"))
	assert.Error(t, err)
}

// ---------------------------------------------------------------------------
// processSecretEnv  — newline stripping, mutual exclusion, missing file
// ---------------------------------------------------------------------------

// envMap helpers let tests inject/get/unset vars in a plain map instead of the
// real process environment, keeping tests hermetic.
type envMap map[string]string

func (m envMap) get(k string) string      { return m[k] }
func (m envMap) set(k, v string) error    { m[k] = v; return nil }
func (m envMap) unset(k string) error     { delete(m, k); return nil }
func (m envMap) setErr(k, v string) error { return errors.New("setenv error") }
func (m envMap) unsetErr(k string) error  { return errors.New("unsetenv error") }

func TestProcessSecretEnv_NotAFileVar(t *testing.T) {
	env := envMap{"WAKAPI_PASSWORD_SALT": "plain"}
	isSecret, err := processSecretEnv("WAKAPI_PASSWORD_SALT=plain", env.get, env.set, env.unset)
	assert.False(t, isSecret)
	assert.NoError(t, err)
}

func TestProcessSecretEnv_MalformedEntry(t *testing.T) {
	env := envMap{}
	isSecret, err := processSecretEnv("JUST_A_KEY", env.get, env.set, env.unset)
	assert.False(t, isSecret)
	assert.NoError(t, err)
}

func TestProcessSecretEnv_StripsTrailingNewline(t *testing.T) {
	dir := t.TempDir()
	secretPath := filepath.Join(dir, "salt")
	require.NoError(t, os.WriteFile(secretPath, []byte("my-salt-value\n"), 0o600))

	env := envMap{}
	entry := "WAKAPI_PASSWORD_SALT_FILE=" + secretPath

	isSecret, err := processSecretEnv(entry, env.get, env.set, env.unset)
	assert.True(t, isSecret)
	assert.NoError(t, err)
	assert.Equal(t, "my-salt-value", env["WAKAPI_PASSWORD_SALT"])
	// _FILE var should be unset
	_, exists := env["WAKAPI_PASSWORD_SALT_FILE"]
	assert.False(t, exists)
}

func TestProcessSecretEnv_StripsCRLF(t *testing.T) {
	dir := t.TempDir()
	secretPath := filepath.Join(dir, "dsn")
	require.NoError(t, os.WriteFile(secretPath, []byte("postgres://u:p@h/db\r\n"), 0o600))

	env := envMap{}
	entry := "WAKAPI_DB_DSN_FILE=" + secretPath

	isSecret, err := processSecretEnv(entry, env.get, env.set, env.unset)
	assert.True(t, isSecret)
	assert.NoError(t, err)
	assert.Equal(t, "postgres://u:p@h/db", env["WAKAPI_DB_DSN"])
}

func TestProcessSecretEnv_PreservesSpacesInPassword(t *testing.T) {
	dir := t.TempDir()
	secretPath := filepath.Join(dir, "pw")
	// Password intentionally starts and ends with spaces; only the trailing \n
	// added by Docker should be removed.
	require.NoError(t, os.WriteFile(secretPath, []byte("  p a s s  \n"), 0o600))

	env := envMap{}
	entry := "WAKAPI_DB_PASSWORD_FILE=" + secretPath

	_, err := processSecretEnv(entry, env.get, env.set, env.unset)
	require.NoError(t, err)
	assert.Equal(t, "  p a s s  ", env["WAKAPI_DB_PASSWORD"])
}

func TestProcessSecretEnv_MutualExclusion(t *testing.T) {
	dir := t.TempDir()
	secretPath := filepath.Join(dir, "salt")
	require.NoError(t, os.WriteFile(secretPath, []byte("from-file\n"), 0o600))

	// The plain env var is already set — _FILE variant must conflict.
	env := envMap{"WAKAPI_PASSWORD_SALT": "from-env"}
	entry := "WAKAPI_PASSWORD_SALT_FILE=" + secretPath

	isSecret, err := processSecretEnv(entry, env.get, env.set, env.unset)
	assert.True(t, isSecret)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "mutually exclusive")
	// Original value must not be overwritten.
	assert.Equal(t, "from-env", env["WAKAPI_PASSWORD_SALT"])
}

func TestProcessSecretEnv_MissingFile(t *testing.T) {
	env := envMap{}
	entry := "WAKAPI_DB_PASSWORD_FILE=/no/such/file/ever"

	isSecret, err := processSecretEnv(entry, env.get, env.set, env.unset)
	assert.True(t, isSecret)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "failed to read secret file")
	// No env var should have been created.
	_, exists := env["WAKAPI_DB_PASSWORD"]
	assert.False(t, exists)
}

func TestProcessSecretEnv_SetenvError(t *testing.T) {
	dir := t.TempDir()
	secretPath := filepath.Join(dir, "secret")
	require.NoError(t, os.WriteFile(secretPath, []byte("val\n"), 0o600))

	env := envMap{}
	entry := "MY_SECRET_FILE=" + secretPath

	_, err := processSecretEnv(entry, env.get, env.setErr, env.unset)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "setenv error")
}

func TestProcessSecretEnv_UnsetenvError(t *testing.T) {
	dir := t.TempDir()
	secretPath := filepath.Join(dir, "secret")
	require.NoError(t, os.WriteFile(secretPath, []byte("val\n"), 0o600))

	env := envMap{}
	entry := "MY_SECRET_FILE=" + secretPath

	_, err := processSecretEnv(entry, env.get, env.set, env.unsetErr)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "unsetenv error")
	// The base key should still have been set before the unset failure.
	assert.Equal(t, "val", env["MY_SECRET"])
}

// ---------------------------------------------------------------------------
// loadSecretFiles — end-to-end smoke test with the real process environment
// ---------------------------------------------------------------------------

func TestLoadSecretFiles_Integration(t *testing.T) {
	dir := t.TempDir()

	saltPath := filepath.Join(dir, "salt")
	dsnPath := filepath.Join(dir, "dsn")
	pwPath := filepath.Join(dir, "pw")

	require.NoError(t, os.WriteFile(saltPath, []byte("my-salt\n"), 0o600))
	require.NoError(t, os.WriteFile(dsnPath, []byte("postgres://u:p@h/db\r\n"), 0o600))
	require.NoError(t, os.WriteFile(pwPath, []byte("  hunter2  \n"), 0o600))

	t.Setenv("WAKAPI_PASSWORD_SALT_FILE", saltPath)
	t.Setenv("WAKAPI_DB_DSN_FILE", dsnPath)
	t.Setenv("WAKAPI_DB_PASSWORD_FILE", pwPath)

	loadSecretFiles()

	assert.Equal(t, "my-salt", os.Getenv("WAKAPI_PASSWORD_SALT"))
	assert.Equal(t, "postgres://u:p@h/db", os.Getenv("WAKAPI_DB_DSN"))
	assert.Equal(t, "  hunter2  ", os.Getenv("WAKAPI_DB_PASSWORD"))

	// _FILE vars should have been cleaned up.
	assert.Empty(t, os.Getenv("WAKAPI_PASSWORD_SALT_FILE"))
	assert.Empty(t, os.Getenv("WAKAPI_DB_DSN_FILE"))
	assert.Empty(t, os.Getenv("WAKAPI_DB_PASSWORD_FILE"))
}
