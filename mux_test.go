package restserver

import (
	"net/http/httptest"
	"testing"
)

func TestCheckAuth(t *testing.T) {
	tests := []struct {
		name               string
		server             *Server
		requestHeaders     map[string]string
		requestMultiHeader map[string][]string
		basicAuth          bool
		basicUser          string
		basicPassword      string
		expectedUser       string
		expectedOk         bool
	}{
		{
			name: "NoAuth enabled",
			server: &Server{
				NoAuth: true,
			},
			expectedOk: true,
		},
		{
			name: "Proxy Auth successful",
			server: &Server{
				ProxyAuthUsername: "X-Remote-User",
			},
			requestHeaders: map[string]string{
				"X-Remote-User": "restic",
			},
			expectedUser: "restic",
			expectedOk:   true,
		},
		{
			name: "Proxy Auth successful with X-Forwarded-User",
			server: &Server{
				ProxyAuthUsername: "X-Forwarded-User",
			},
			requestHeaders: map[string]string{
				"X-Forwarded-User": "alice",
			},
			expectedUser: "alice",
			expectedOk:   true,
		},
		{
			name: "Proxy Auth empty header",
			server: &Server{
				ProxyAuthUsername: "X-Remote-User",
			},
			requestHeaders: map[string]string{
				"X-Remote-User": "",
			},
			expectedOk: false,
		},
		{
			name: "Proxy Auth missing header",
			server: &Server{
				ProxyAuthUsername: "X-Remote-User",
			},
			expectedOk: false,
		},
		{
			name:   "Proxy Auth send but not enabled",
			server: &Server{},
			requestHeaders: map[string]string{
				"X-Remote-User": "restic",
			},
			expectedOk: false,
		},
		{
			name: "Proxy Auth whitespace-only header",
			server: &Server{
				ProxyAuthUsername: "X-Remote-User",
			},
			requestHeaders: map[string]string{
				"X-Remote-User": "   \t  ",
			},
			expectedOk: false,
		},
		{
			name: "Proxy Auth multi-valued header",
			server: &Server{
				ProxyAuthUsername: "X-Remote-User",
			},
			requestMultiHeader: map[string][]string{
				"X-Remote-User": {"alice", "bob"},
			},
			expectedOk: false,
		},
		{
			name: "Proxy Auth username with newline",
			server: &Server{
				ProxyAuthUsername: "X-Remote-User",
			},
			requestHeaders: map[string]string{
				"X-Remote-User": "evil\nX-Injected: yes",
			},
			expectedOk: false,
		},
		{
			name: "Proxy Auth username with carriage return",
			server: &Server{
				ProxyAuthUsername: "X-Remote-User",
			},
			requestHeaders: map[string]string{
				"X-Remote-User": "user\r",
			},
			expectedOk: false,
		},
		{
			name: "Proxy Auth username with null byte",
			server: &Server{
				ProxyAuthUsername: "X-Remote-User",
			},
			requestHeaders: map[string]string{
				"X-Remote-User": "user\x00",
			},
			expectedOk: false,
		},
		{
			name: "Proxy Auth username with path separator",
			server: &Server{
				ProxyAuthUsername: "X-Remote-User",
			},
			requestHeaders: map[string]string{
				"X-Remote-User": "../etc/passwd",
			},
			expectedOk: false,
		},
		{
			name: "Proxy Auth username with backslash",
			server: &Server{
				ProxyAuthUsername: "X-Remote-User",
			},
			requestHeaders: map[string]string{
				"X-Remote-User": "user\\evil",
			},
			expectedOk: false,
		},
		{
			name: "Proxy Auth username with control character",
			server: &Server{
				ProxyAuthUsername: "X-Remote-User",
			},
			requestHeaders: map[string]string{
				"X-Remote-User": "user\x01",
			},
			expectedOk: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest("GET", "/", nil)
			for header, value := range tt.requestHeaders {
				req.Header.Set(header, value)
			}
			for header, values := range tt.requestMultiHeader {
				for i, v := range values {
					if i == 0 {
						req.Header.Set(header, v)
					} else {
						req.Header.Add(header, v)
					}
				}
			}
			if tt.basicAuth {
				req.SetBasicAuth(tt.basicUser, tt.basicPassword)
			}

			username, ok := tt.server.checkAuth(req)
			if username != tt.expectedUser || ok != tt.expectedOk {
				t.Errorf("expected (%v, %v), got (%v, %v)", tt.expectedUser, tt.expectedOk, username, ok)
			}
		})
	}
}
