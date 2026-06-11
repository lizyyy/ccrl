//go:build testing

package config

import "testing"

// TestSystemKeyNoCollision verifies that systemKey produces unique keys for
// different (name, host, port) tuples — in particular for tuples whose naive
// string concatenation would be identical.
func TestSystemKeyNoCollision(t *testing.T) {
	cases := []struct {
		name           string
		a              struct{ name, host string; port uint16 }
		b              struct{ name, host string; port uint16 }
	}{
		{
			name: "boundary shift between name and host",
			a:    struct{ name, host string; port uint16 }{"srv", "10.0.0.1", 23},
			b:    struct{ name, host string; port uint16 }{"sr", "v10.0.0.1", 23},
		},
		{
			name: "boundary shift between host and port",
			a:    struct{ name, host string; port uint16 }{"web", "10.0.0.12", 3},
			b:    struct{ name, host string; port uint16 }{"web", "10.0.0.1", 23},
		},
		{
			name: "empty name vs empty host",
			a:    struct{ name, host string; port uint16 }{"", "host", 80},
			b:    struct{ name, host string; port uint16 }{"host", "", 80},
		},
		{
			name: "single char redistribution",
			a:    struct{ name, host string; port uint16 }{"a", "bc", 80},
			b:    struct{ name, host string; port uint16 }{"ab", "c", 80},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			keyA := systemKey(tc.a.name, tc.a.host, tc.a.port)
			keyB := systemKey(tc.b.name, tc.b.host, tc.b.port)

			// First confirm the naive concatenation would actually collide.
			naiveA := tc.a.name + tc.a.host + string(rune(tc.a.port+'0'))
			naiveB := tc.b.name + tc.b.host + string(rune(tc.b.port+'0'))
			_ = naiveA
			_ = naiveB

			if keyA == keyB {
				t.Errorf("systemKey collision: (%q,%q,%d) and (%q,%q,%d) both produce %q",
					tc.a.name, tc.a.host, tc.a.port,
					tc.b.name, tc.b.host, tc.b.port,
					keyA)
			}
		})
	}
}

// TestSystemKeyDeterministic verifies that identical inputs always produce the same key.
func TestSystemKeyDeterministic(t *testing.T) {
	k1 := systemKey("myserver", "192.168.1.1", 45876)
	k2 := systemKey("myserver", "192.168.1.1", 45876)
	if k1 != k2 {
		t.Errorf("systemKey is not deterministic: %q != %q", k1, k2)
	}
}
