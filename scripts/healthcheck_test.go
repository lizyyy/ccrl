package main

import (
	"testing"
)

func TestBuildHealthURL(t *testing.T) {
	tests := []struct {
		name         string
		overrideURL  string
		listenIPv4   string
		listenIPv6   string
		listenSocket string
		port         string
		basePath     string
		scheme       string
		want         string
	}{
		{
			name:       "default (no env vars, backward compatible)",
			listenIPv4: "127.0.0.1",
			port:       "3000",
			basePath:   "/",
			scheme:     "http",
			want:       "http://127.0.0.1:3000/api/health",
		},
		{
			name:       "custom port",
			listenIPv4: "127.0.0.1",
			port:       "8080",
			basePath:   "/",
			scheme:     "http",
			want:       "http://127.0.0.1:8080/api/health",
		},
		{
			name:       "custom IPv4 address",
			listenIPv4: "0.0.0.0",
			port:       "3000",
			basePath:   "/",
			scheme:     "http",
			want:       "http://0.0.0.0:3000/api/health",
		},
		{
			name:       "non-loopback IPv4",
			listenIPv4: "192.168.1.100",
			port:       "3000",
			basePath:   "/",
			scheme:     "http",
			want:       "http://192.168.1.100:3000/api/health",
		},
		{
			name:       "IPv6 loopback",
			listenIPv6: "::1",
			port:       "3000",
			basePath:   "/",
			scheme:     "http",
			want:       "http://[::1]:3000/api/health",
		},
		{
			name:       "IPv6 full address",
			listenIPv6: "2001:db8::1",
			port:       "8080",
			basePath:   "/",
			scheme:     "http",
			want:       "http://[2001:db8::1]:8080/api/health",
		},
		{
			name:       "IPv4 takes priority over IPv6",
			listenIPv4: "127.0.0.1",
			listenIPv6: "::1",
			port:       "3000",
			basePath:   "/",
			scheme:     "http",
			want:       "http://127.0.0.1:3000/api/health",
		},
		{
			name:       "IPv4 disabled with dash falls through to IPv6",
			listenIPv4: "-",
			listenIPv6: "::1",
			port:       "3000",
			basePath:   "/",
			scheme:     "http",
			want:       "http://[::1]:3000/api/health",
		},
		{
			name:         "IPv4 and IPv6 disabled, falls through to socket",
			listenIPv4:   "-",
			listenIPv6:   "-",
			listenSocket: "/var/run/wakapi.sock",
			port:         "3000",
			basePath:     "/",
			scheme:       "http",
			want:         "http://unix/api/health",
		},
		{
			name:         "socket disabled with dash ignored",
			listenSocket: "-",
			port:         "3000",
			basePath:     "/",
			scheme:       "http",
			want:         "http://127.0.0.1:3000/api/health",
		},
		{
			name:        "override URL without health endpoint",
			overrideURL: "http://my-proxy.internal:9090",
			port:        "3000",
			basePath:    "/",
			scheme:      "http",
			want:        "http://my-proxy.internal:9090/api/health",
		},
		{
			name:        "override URL with health endpoint already present",
			overrideURL: "http://my-proxy.internal:9090/api/health",
			port:        "3000",
			basePath:    "/",
			scheme:      "http",
			want:        "http://my-proxy.internal:9090/api/health",
		},
		{
			name:        "override URL with trailing slash",
			overrideURL: "http://my-proxy.internal:9090/",
			port:        "3000",
			basePath:    "/",
			scheme:      "http",
			want:        "http://my-proxy.internal:9090/api/health",
		},
		{
			name:        "override URL takes priority over listen addresses",
			overrideURL: "https://health.example.com/check",
			listenIPv4:  "10.0.0.1",
			port:        "3000",
			basePath:    "/",
			scheme:      "http",
			want:        "https://health.example.com/check",
		},
		{
			name:       "custom base path",
			listenIPv4: "127.0.0.1",
			port:       "3000",
			basePath:   "/wakapi",
			scheme:     "http",
			want:       "http://127.0.0.1:3000/wakapi/api/health",
		},
		{
			name:       "base path with trailing slash",
			listenIPv4: "127.0.0.1",
			port:       "3000",
			basePath:   "/wakapi/",
			scheme:     "http",
			want:       "http://127.0.0.1:3000/wakapi/api/health",
		},
		{
			name:       "base path with leading slash stripped",
			listenIPv4: "127.0.0.1",
			port:       "3000",
			basePath:   "wakapi",
			scheme:     "http",
			want:       "http://127.0.0.1:3000/wakapi/api/health",
		},
		{
			name:       "TLS / HTTPS scheme",
			listenIPv4: "127.0.0.1",
			port:       "3000",
			basePath:   "/",
			scheme:     "https",
			want:       "https://127.0.0.1:3000/api/health",
		},
		{
			name:       "TLS with IPv6",
			listenIPv6: "::1",
			port:       "3000",
			basePath:   "/",
			scheme:     "https",
			want:       "https://[::1]:3000/api/health",
		},
		{
			name:       "TLS with base path",
			listenIPv4: "10.0.0.1",
			port:       "443",
			basePath:   "/app",
			scheme:     "https",
			want:       "https://10.0.0.1:443/app/api/health",
		},
		{
			name:       "empty IPv4 string falls through to IPv6",
			listenIPv4: "",
			listenIPv6: "::1",
			port:       "3000",
			basePath:   "/",
			scheme:     "http",
			want:       "http://[::1]:3000/api/health",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := buildHealthURL(
				tt.overrideURL,
				tt.listenIPv4,
				tt.listenIPv6,
				tt.listenSocket,
				tt.port,
				tt.basePath,
				tt.scheme,
			)
			if got != tt.want {
				t.Errorf("buildHealthURL() = %q, want %q", got, tt.want)
			}
		})
	}
}
