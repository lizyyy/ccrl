package utils

import "testing"

func TestBuildHealthcheckURL(t *testing.T) {
	tests := []struct {
		name           string
		healthcheckURL string
		listenIPv4     string
		listenIPv6     string
		port           string
		want           string
	}{
		{
			name: "all defaults (empty env)",
			want: "http://127.0.0.1:3000/api/health",
		},
		{
			name: "custom port only",
			port: "8080",
			want: "http://127.0.0.1:8080/api/health",
		},
		{
			name:           "custom healthcheck URL takes priority",
			healthcheckURL: "https://myhost:9090/health",
			listenIPv4:     "10.0.0.1",
			port:           "8080",
			want:           "https://myhost:9090/health",
		},
		{
			name:       "explicit IPv4 address",
			listenIPv4: "192.168.1.100",
			port:       "3000",
			want:       "http://192.168.1.100:3000/api/health",
		},
		{
			name:       "IPv4 wildcard mapped to loopback",
			listenIPv4: "0.0.0.0",
			port:       "3000",
			want:       "http://127.0.0.1:3000/api/health",
		},
		{
			name:       "IPv4 disabled, IPv6 loopback",
			listenIPv4: "-",
			listenIPv6: "::1",
			port:       "3000",
			want:       "http://[::1]:3000/api/health",
		},
		{
			name:       "IPv4 disabled, IPv6 wildcard mapped to loopback",
			listenIPv4: "-",
			listenIPv6: "::",
			port:       "3000",
			want:       "http://[::1]:3000/api/health",
		},
		{
			name:       "IPv4 disabled, explicit IPv6 address",
			listenIPv4: "-",
			listenIPv6: "fd12::1",
			port:       "4000",
			want:       "http://[fd12::1]:4000/api/health",
		},
		{
			name:       "both disabled falls back to default",
			listenIPv4: "-",
			listenIPv6: "-",
			port:       "3000",
			want:       "http://127.0.0.1:3000/api/health",
		},
		{
			name:       "IPv4 disabled, IPv6 empty falls back to default",
			listenIPv4: "-",
			listenIPv6: "",
			port:       "5000",
			want:       "http://127.0.0.1:5000/api/health",
		},
		{
			name:       "port defaults to 3000 when empty",
			listenIPv4: "-",
			listenIPv6: "::1",
			want:       "http://[::1]:3000/api/health",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := BuildHealthcheckURL(tc.healthcheckURL, tc.listenIPv4, tc.listenIPv6, tc.port)
			if got != tc.want {
				t.Errorf("BuildHealthcheckURL(%q, %q, %q, %q)\n  got  = %s\n  want = %s",
					tc.healthcheckURL, tc.listenIPv4, tc.listenIPv6, tc.port, got, tc.want)
			}
		})
	}
}
