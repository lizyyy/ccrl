package goversion

import (
	"testing"
)

func TestParse(t *testing.T) {
	tests := []struct {
		input string
		want  Version
	}{
		// standard releases
		{"go1.24.2", Version{Major: 1, Minor: 24, Patch: 2}},
		{"go1.21.0", Version{Major: 1, Minor: 21, Patch: 0}},
		{"go1.0.1", Version{Major: 1, Minor: 0, Patch: 1}},

		// missing patch number (valid, patch defaults to 0)
		{"go1.24", Version{Major: 1, Minor: 24, Patch: 0}},
		{"go1.21", Version{Major: 1, Minor: 21, Patch: 0}},

		// pre-release suffixes
		{"go1.24rc1", Version{Major: 1, Minor: 24, Patch: 0, IsPreRelease: true}},
		{"go1.21rc2", Version{Major: 1, Minor: 21, Patch: 0, IsPreRelease: true}},
		{"go1.24beta1", Version{Major: 1, Minor: 24, Patch: 0, IsPreRelease: true}},
		{"go1.24alpha1", Version{Major: 1, Minor: 24, Patch: 0, IsPreRelease: true}},

		// devel builds
		{"devel go1.25-abcdef Mon Jan 1 00:00:00 2025 +0000", Version{IsDevel: true}},
		{"devel +abc123 Mon Jan 1 00:00:00 2025 +0000", Version{IsDevel: true}},

		// minor == 0 should parse correctly (not be treated as failure)
		{"go2.0", Version{Major: 2, Minor: 0, Patch: 0}},
		{"go2.0.1", Version{Major: 2, Minor: 0, Patch: 1}},

		// invalid / unparseable -> zero value
		{"", Version{}},
		{"1.21.0", Version{}},    // missing "go" prefix
		{"go", Version{}},        // no version number
		{"goFoo", Version{}},     // not a number
		{"go1", Version{}},       // only major
		{"go1.2.3.4", Version{}}, // too many parts
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			got := Parse(tt.input)
			if got != tt.want {
				t.Errorf("Parse(%q) = %+v, want %+v", tt.input, got, tt.want)
			}
		})
	}
}

func TestVersion_AtLeast(t *testing.T) {
	tests := []struct {
		name  string
		v     Version
		other Version
		want  bool
	}{
		// equal versions
		{"equal", Version{Major: 1, Minor: 24, Patch: 0}, Version{Major: 1, Minor: 24, Patch: 0}, true},

		// clearly newer
		{"higher patch", Version{Major: 1, Minor: 24, Patch: 3}, Version{Major: 1, Minor: 24, Patch: 0}, true},
		{"higher minor", Version{Major: 1, Minor: 25, Patch: 0}, Version{Major: 1, Minor: 24, Patch: 0}, true},
		{"higher major", Version{Major: 2, Minor: 0, Patch: 0}, Version{Major: 1, Minor: 24, Patch: 0}, true},

		// clearly older
		{"lower patch", Version{Major: 1, Minor: 24, Patch: 0}, Version{Major: 1, Minor: 24, Patch: 3}, false},
		{"lower minor", Version{Major: 1, Minor: 23, Patch: 0}, Version{Major: 1, Minor: 24, Patch: 0}, false},
		{"lower major", Version{Major: 0, Minor: 99, Patch: 9}, Version{Major: 1, Minor: 0, Patch: 0}, false},

		// cross-component: higher minor must outweigh lower patch (old bug)
		{"higher minor lower patch", Version{Major: 1, Minor: 25, Patch: 0}, Version{Major: 1, Minor: 24, Patch: 3}, true},
		// cross-component: higher major must outweigh lower minor (old bug)
		{"higher major lower minor", Version{Major: 2, Minor: 0, Patch: 0}, Version{Major: 1, Minor: 99, Patch: 9}, true},

		// pre-release vs release at same version
		{"prerelease same version", Version{Major: 1, Minor: 24, Patch: 0, IsPreRelease: true}, Version{Major: 1, Minor: 24, Patch: 0}, false},
		// pre-release of a higher minor still satisfies
		{"prerelease higher minor", Version{Major: 1, Minor: 25, Patch: 0, IsPreRelease: true}, Version{Major: 1, Minor: 24, Patch: 0}, true},

		// devel always satisfies
		{"devel", Version{IsDevel: true}, Version{Major: 99, Minor: 99, Patch: 99}, true},

		// zero value (parse failure) never satisfies (old bug: used to return true)
		{"zero value", Version{}, Version{Major: 1, Minor: 24, Patch: 0}, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.v.AtLeast(tt.other)
			if got != tt.want {
				t.Errorf("%+v.AtLeast(%+v) = %v, want %v", tt.v, tt.other, got, tt.want)
			}
		})
	}
}
