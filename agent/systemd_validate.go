package agent

import (
	"errors"
	"strings"
	"unicode"
)

// maxUnitNameLength is systemd's maximum unit name length (UNIT_NAME_MAX),
// including the type suffix.
const maxUnitNameLength = 255

// errInvalidServiceName is returned when a requested service name is not a valid
// systemd .service unit name.
var errInvalidServiceName = errors.New("invalid service name")

// nonServiceUnitSuffixes are systemd unit type suffixes other than ".service".
// A request ending in one of these is rejected so a service-detail lookup can
// never be redirected to a different unit type.
var nonServiceUnitSuffixes = []string{
	".socket",
	".target",
	".device",
	".mount",
	".automount",
	".swap",
	".timer",
	".path",
	".slice",
	".scope",
}

// validateServiceName checks that serviceName refers to a legitimate systemd
// .service unit and returns the normalized unit name (always ending in
// ".service"). It rejects empty input, any whitespace, path separators, glob
// wildcards, other unit types, and any character outside the set systemd permits
// in unit names. It performs string validation only and never contacts systemd,
// so it is safe to call (and test) on any platform.
func validateServiceName(serviceName string) (string, error) {
	if serviceName == "" {
		return "", errInvalidServiceName
	}
	// Reject any whitespace (spaces, tabs, newlines, etc.).
	if strings.IndexFunc(serviceName, unicode.IsSpace) >= 0 {
		return "", errInvalidServiceName
	}

	// Reject names targeting a non-service unit type. Compared case-insensitively
	// so that e.g. ".Socket" cannot slip through.
	lower := strings.ToLower(serviceName)
	for _, suffix := range nonServiceUnitSuffixes {
		if strings.HasSuffix(lower, suffix) {
			return "", errInvalidServiceName
		}
	}

	// Strip an optional ".service" suffix to isolate the unit name prefix.
	prefix := serviceName
	if strings.HasSuffix(lower, ".service") {
		prefix = serviceName[:len(serviceName)-len(".service")]
	}

	// The prefix must be non-empty and must not start with a dot, which would
	// indicate an empty name component or a path-like value such as "..".
	if prefix == "" || strings.HasPrefix(prefix, ".") {
		return "", errInvalidServiceName
	}

	// Every remaining character must be one systemd permits in a unit name. This
	// rejects path separators ("/", "\"), glob wildcards ("*", "?", "[", "]")
	// and any other unexpected input.
	for _, r := range prefix {
		if !isValidUnitNameChar(r) {
			return "", errInvalidServiceName
		}
	}

	unitName := prefix + ".service"
	if len(unitName) > maxUnitNameLength {
		return "", errInvalidServiceName
	}
	return unitName, nil
}

// isValidUnitNameChar reports whether r is allowed in a systemd unit name. The
// permitted set mirrors systemd's own VALID_CHARS (ASCII letters, digits and
// ":-_.") plus "@" for template/instance units.
func isValidUnitNameChar(r rune) bool {
	switch {
	case r >= 'a' && r <= 'z':
		return true
	case r >= 'A' && r <= 'Z':
		return true
	case r >= '0' && r <= '9':
		return true
	}
	switch r {
	case ':', '-', '_', '.', '@':
		return true
	}
	return false
}
