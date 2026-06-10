// Package goversion provides Go version parsing and comparison utilities.
package goversion

import (
	"fmt"
	"strconv"
	"strings"
)

// GoVersion represents a parsed Go version.
type GoVersion struct {
	Major int
	Minor int
	Patch int
}

// parseLeadingInt parses the leading decimal digits of s as an integer.
// Any non-digit suffix (e.g. "rc1", "-beta") is ignored.
func parseLeadingInt(s string) (int, error) {
	i := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	if i == 0 {
		return 0, fmt.Errorf("no leading integer in %q", s)
	}
	return strconv.Atoi(s[:i])
}

// ParseGoVersion parses the Go version string s. If s cannot be parsed, the
// returned GoVersion is the zero value (empty).
//
// Recognised formats include:
//
//	go1.24, go1.24.0, go1.24.1,
//	go1.24rc1, go1.24.0-rc1,
//	devel +abcdef (treated as a very high version so it always passes AtLeast)
func ParseGoVersion(s string) (v GoVersion) {
	// "devel" builds (tip/master) are always newer than any release.
	if strings.HasPrefix(s, "devel") {
		return GoVersion{Major: 999, Minor: 999, Patch: 999}
	}

	if !strings.HasPrefix(s, "go") {
		return GoVersion{}
	}

	s = s[2:]
	data := strings.Split(s, ".")
	if len(data) < 1 || len(data) > 3 {
		return GoVersion{}
	}

	var err error

	v.Major, err = parseLeadingInt(data[0])
	if err != nil {
		return GoVersion{}
	}

	if len(data) >= 2 {
		v.Minor, err = parseLeadingInt(data[1])
		if err != nil {
			return GoVersion{}
		}
	}

	if len(data) >= 3 {
		v.Patch, err = parseLeadingInt(data[2])
		if err != nil {
			return GoVersion{}
		}
	}

	return
}

// AtLeast returns true if v is at least as new as other.
// An empty (unparseable) GoVersion is treated as too old so that a build
// using an unknown Go version fails the minimum-version check instead of
// silently passing.
func (v GoVersion) AtLeast(other GoVersion) bool {
	if v.Major != other.Major {
		return v.Major > other.Major
	}
	if v.Minor != other.Minor {
		return v.Minor > other.Minor
	}
	return v.Patch >= other.Patch
}

func (v GoVersion) String() string {
	return fmt.Sprintf("Go %d.%d.%d", v.Major, v.Minor, v.Patch)
}
