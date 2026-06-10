package goversion

import (
	"fmt"
	"strconv"
	"strings"
)

// Version is a parsed Go version.
type Version struct {
	Major        int
	Minor        int
	Patch        int
	IsDevel      bool // built from development branch
	IsPreRelease bool // release candidate or beta (e.g. go1.24rc1)
}

// Parse parses a Go version string as returned by runtime.Version().
// If s cannot be parsed the returned Version is the zero value.
//
// Supported formats:
//
//   - "go1.24.2"       → {1, 24, 2, false, false}
//   - "go1.24"         → {1, 24, 0, false, false}  (missing patch is 0)
//   - "go1.24rc1"      → {1, 24, 0, false, true}   (pre-release)
//   - "go1.24beta2"    → {1, 24, 0, false, true}
//   - "devel ..."      → {0, 0, 0, true, false}    (development build)
func Parse(s string) Version {
	// development builds: always satisfy version checks
	if strings.HasPrefix(s, "devel") {
		return Version{IsDevel: true}
	}

	if !strings.HasPrefix(s, "go") {
		return Version{}
	}

	s = s[2:]
	parts := strings.SplitN(s, ".", 3)
	if len(parts) < 2 || len(parts) > 3 {
		return Version{}
	}

	major, err := strconv.Atoi(parts[0])
	if err != nil {
		return Version{}
	}

	// The minor part may carry a pre-release suffix like "21rc2" or "24beta1".
	// Find the leading digits and treat any remainder as a pre-release marker.
	minorStr := parts[1]
	i := 0
	for i < len(minorStr) && minorStr[i] >= '0' && minorStr[i] <= '9' {
		i++
	}
	if i == 0 {
		return Version{}
	}
	isPreRelease := i < len(minorStr) // trailing non-digit text -> rc / beta / alpha
	minor, err := strconv.Atoi(minorStr[:i])
	if err != nil {
		return Version{}
	}

	patch := 0
	if len(parts) == 3 {
		patch, err = strconv.Atoi(parts[2])
		if err != nil {
			return Version{}
		}
	}

	return Version{
		Major:        major,
		Minor:        minor,
		Patch:        patch,
		IsPreRelease: isPreRelease,
	}
}

// AtLeast returns true if v is at least as new as other.
// A devel build always satisfies the check.
// A zero-value Version (failed parse) never satisfies it.
func (v Version) AtLeast(other Version) bool {
	if v.IsDevel {
		return true
	}

	// zero value means the version string was not recognised
	if v.Major == 0 && v.Minor == 0 && v.Patch == 0 {
		return false
	}

	if v.Major != other.Major {
		return v.Major > other.Major
	}
	if v.Minor != other.Minor {
		return v.Minor > other.Minor
	}
	if v.Patch != other.Patch {
		return v.Patch > other.Patch
	}

	// same numeric version: a pre-release is older than the release
	if v.IsPreRelease && !other.IsPreRelease {
		return false
	}

	return true
}

func (v Version) String() string {
	if v.IsDevel {
		return "Go (devel)"
	}
	return fmt.Sprintf("Go %d.%d.%d", v.Major, v.Minor, v.Patch)
}
