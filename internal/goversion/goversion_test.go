package goversion

import (
	"testing"
)

func TestParseGoVersion(t *testing.T) {
	tests := []struct {
		input string
		want  GoVersion
	}{
		// Standard release versions
		{"go1.24", GoVersion{1, 24, 0}},
		{"go1.24.0", GoVersion{1, 24, 0}},
		{"go1.24.1", GoVersion{1, 24, 1}},
		{"go1.22.5", GoVersion{1, 22, 5}},
		{"go1.0.0", GoVersion{1, 0, 0}},
		{"go2.0.0", GoVersion{2, 0, 0}},
		{"go1.12", GoVersion{1, 12, 0}},

		// Pre-release (rc/beta) suffixes
		{"go1.24rc1", GoVersion{1, 24, 0}},
		{"go1.24rc2", GoVersion{1, 24, 0}},
		{"go1.24.0-rc1", GoVersion{1, 24, 0}},
		{"go1.24.1-rc2", GoVersion{1, 24, 1}},
		{"go1.24beta1", GoVersion{1, 24, 0}},
		{"go1.24.0rc1", GoVersion{1, 24, 0}},

		// devel versions – always treated as very high
		{"devel +abc123", GoVersion{999, 999, 999}},
		{"devel", GoVersion{999, 999, 999}},
		{"devel +abc123 Fri Jun 13 12:00:00 2025 +0000", GoVersion{999, 999, 999}},

		// Unparseable / empty
		{"", GoVersion{}},
		{"invalid", GoVersion{}},
		{"go", GoVersion{}},
		{"goabc", GoVersion{}},
		{"go1", GoVersion{1, 0, 0}},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			got := ParseGoVersion(tt.input)
			if got != tt.want {
				t.Errorf("ParseGoVersion(%q) = %+v, want %+v", tt.input, got, tt.want)
			}
		})
	}
}

func TestGoVersionAtLeast(t *testing.T) {
	tests := []struct {
		v     GoVersion
		other GoVersion
		want  bool
		desc  string
	}{
		// Equal versions
		{GoVersion{1, 24, 0}, GoVersion{1, 24, 0}, true, "equal"},
		{GoVersion{1, 0, 0}, GoVersion{1, 0, 0}, true, "equal zeros"},

		// Higher patch
		{GoVersion{1, 24, 1}, GoVersion{1, 24, 0}, true, "higher patch"},
		{GoVersion{1, 24, 0}, GoVersion{1, 24, 1}, false, "lower patch"},

		// Higher minor
		{GoVersion{1, 25, 0}, GoVersion{1, 24, 0}, true, "higher minor"},
		{GoVersion{1, 23, 0}, GoVersion{1, 24, 0}, false, "lower minor"},

		// Higher major
		{GoVersion{2, 0, 0}, GoVersion{1, 24, 0}, true, "higher major"},
		{GoVersion{1, 0, 0}, GoVersion{2, 0, 0}, false, "lower major"},

		// Cross-component: these were bugs in the old implementation
		{GoVersion{1, 24, 0}, GoVersion{1, 23, 5}, true, "higher minor lower patch"},
		{GoVersion{2, 0, 0}, GoVersion{1, 25, 0}, true, "higher major lower minor and patch"},
		{GoVersion{1, 23, 99}, GoVersion{1, 24, 0}, false, "lower minor higher patch"},

		// Empty (unparseable) GoVersion must NOT pass
		{GoVersion{}, GoVersion{1, 24, 0}, false, "empty version fails"},
		{GoVersion{}, GoVersion{1, 0, 0}, false, "empty version fails against 1.0"},

		// devel (very high) version always passes
		{GoVersion{999, 999, 999}, GoVersion{1, 24, 0}, true, "devel passes"},
	}

	for _, tt := range tests {
		t.Run(tt.desc, func(t *testing.T) {
			got := tt.v.AtLeast(tt.other)
			if got != tt.want {
				t.Errorf("%+v.AtLeast(%+v) = %v, want %v", tt.v, tt.other, got, tt.want)
			}
		})
	}
}

func TestGoVersionString(t *testing.T) {
	v := GoVersion{1, 24, 3}
	if s := v.String(); s != "Go 1.24.3" {
		t.Errorf("String() = %q, want %q", s, "Go 1.24.3")
	}
}

func TestParseGoVersionDevelAtLeast(t *testing.T) {
	v := ParseGoVersion("devel +abc123 Fri Jun 13 12:00:00 2025 +0000")
	min := GoVersion{1, 24, 0}
	if !v.AtLeast(min) {
		t.Errorf("devel version %v should satisfy %v", v, min)
	}
}

func TestParseGoVersionRoundTrip(t *testing.T) {
	v := ParseGoVersion("go1.24.1")
	if v != (GoVersion{1, 24, 1}) {
		t.Fatalf("unexpected parse: %+v", v)
	}
	if !v.AtLeast(GoVersion{1, 24, 0}) {
		t.Error("go1.24.1 should be >= 1.24.0")
	}
	if v.AtLeast(GoVersion{1, 25, 0}) {
		t.Error("go1.24.1 should NOT be >= 1.25.0")
	}
}

// TestParseGoVersionBelowMinimum verifies that an older Go version is
// correctly identified as below the minimum.
func TestParseGoVersionBelowMinimum(t *testing.T) {
	v := ParseGoVersion("go1.21.3")
	min := GoVersion{1, 24, 0}
	if v.AtLeast(min) {
		t.Errorf("go1.21.3 should NOT satisfy >= 1.24.0")
	}
}

// TestParseGoVersionRCSuffixes tests various rc/beta suffix formats
// to ensure they are not misjudged.
func TestParseGoVersionRCSuffixes(t *testing.T) {
	cases := []string{
		"go1.24rc1",
		"go1.24.0-rc1",
		"go1.24.0rc1",
		"go1.24beta1",
	}
	min := GoVersion{1, 24, 0}
	for _, s := range cases {
		v := ParseGoVersion(s)
		if !v.AtLeast(min) {
			t.Errorf("ParseGoVersion(%q) = %v, should satisfy %v", s, v, min)
		}
	}
}
