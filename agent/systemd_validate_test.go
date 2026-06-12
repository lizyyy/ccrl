//go:build testing

package agent

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestValidateServiceName(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    string
		wantErr bool
	}{
		// Valid names (suffix is appended/normalized as needed).
		{"plain name gets suffix", "nginx", "nginx.service", false},
		{"already has suffix", "nginx.service", "nginx.service", false},
		{"suffix case normalized", "nginx.SERVICE", "nginx.service", false},
		{"instance unit with suffix", "getty@tty1.service", "getty@tty1.service", false},
		{"instance unit without suffix", "user@1000", "user@1000.service", false},
		{"dotted reverse-dns prefix", "dbus-org.freedesktop.NetworkManager.service", "dbus-org.freedesktop.NetworkManager.service", false},
		{"non-unit dotted suffix treated as service", "foo.bar", "foo.bar.service", false},
		{"colon underscore dash digits", "my_service-1:foo", "my_service-1:foo.service", false},
		{"single char", "a", "a.service", false},
		{"max length", strings.Repeat("a", 247), strings.Repeat("a", 247) + ".service", false},

		// Empty / whitespace.
		{"empty", "", "", true},
		{"only space", " ", "", true},
		{"leading space", " nginx", "", true},
		{"trailing space", "nginx ", "", true},
		{"internal space", "ngi nx", "", true},
		{"tab", "nginx\t", "", true},
		{"newline", "nginx\n", "", true},

		// Paths and path-like values.
		{"path traversal", "../etc/passwd", "", true},
		{"absolute path", "/etc/passwd", "", true},
		{"slash", "foo/bar", "", true},
		{"backslash", "foo\\bar", "", true},
		{"leading dot", ".foo", "", true},
		{"single dot", ".", "", true},
		{"double dot", "..", "", true},

		// Glob wildcards.
		{"asterisk", "*", "", true},
		{"trailing asterisk", "nginx*", "", true},
		{"question mark", "ngin?x", "", true},
		{"glob brackets", "foo[abc]", "", true},
		{"exclamation", "foo!", "", true},
		{"percent specifier", "foo%n", "", true},

		// Other unit types.
		{"socket", "foo.socket", "", true},
		{"timer", "foo.timer", "", true},
		{"mount", "foo.mount", "", true},
		{"target", "foo.target", "", true},
		{"path unit", "foo.path", "", true},
		{"slice", "foo.slice", "", true},
		{"scope", "foo.scope", "", true},
		{"device", "foo.device", "", true},
		{"automount", "foo.automount", "", true},
		{"swap", "foo.swap", "", true},
		{"socket mixed case", "foo.Socket", "", true},
		{"timer upper case", "FOO.TIMER", "", true},

		// Suffix-only and over-length.
		{"suffix only", ".service", "", true},
		{"too long", strings.Repeat("a", 256), "", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := validateServiceName(tt.input)
			if tt.wantErr {
				assert.ErrorIs(t, err, errInvalidServiceName)
				assert.Empty(t, got)
				return
			}
			assert.NoError(t, err)
			assert.Equal(t, tt.want, got)
			assert.True(t, strings.HasSuffix(got, ".service"), "normalized name must end in .service")
		})
	}
}
