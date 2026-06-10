package restserver

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCheckAuth(t *testing.T) {
	tests := []struct {
		name           string
		server         *Server
		requestHeaders map[string]string
		basicAuth      bool
		basicUser      string
		basicPassword  string
		expectedUser   string
		expectedOk     bool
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
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest("GET", "/", nil)
			for header, value := range tt.requestHeaders {
				req.Header.Set(header, value)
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

func TestMetricsAuth(t *testing.T) {
	// bcrypt hash of password "test"
	const htpasswdContent = "restic:$2y$05$z/OEmNQamd6m6LSegUErh.r/Owk9Xwmc5lxDheIuHY2Z7XiS6FtJm\n" +
		"metrics:$2y$05$z/OEmNQamd6m6LSegUErh.r/Owk9Xwmc5lxDheIuHY2Z7XiS6FtJm\n"

	tests := []struct {
		name          string
		server        Server
		needsHtpasswd bool
		basicAuth     *[2]string // {user, pass}; nil means no basic auth header
		headers       map[string]string
		wantCode      int // 0 means just verify no prometheus content (prometheus disabled)
	}{
		// --prometheus disabled: /metrics must not serve Prometheus data
		{
			name:   "prometheus disabled",
			server: Server{NoAuth: true},
		},

		// --prometheus --prometheus-no-auth: always accessible, auth skipped entirely
		{
			name:     "prometheus-no-auth without credentials",
			server:   Server{NoAuth: true, Prometheus: true, PrometheusNoAuth: true},
			wantCode: http.StatusOK,
		},
		{
			name:      "prometheus-no-auth ignores basic auth",
			server:    Server{NoAuth: true, Prometheus: true, PrometheusNoAuth: true},
			basicAuth: &[2]string{"restic", "test"},
			wantCode:  http.StatusOK,
		},
		{
			name:     "prometheus-no-auth ignores private-repos",
			server:   Server{NoAuth: true, Prometheus: true, PrometheusNoAuth: true, PrivateRepos: true},
			wantCode: http.StatusOK,
		},

		// --prometheus with --no-auth (wrapMetricsAuth used, checkAuth returns ("", true))
		{
			name:     "no-auth passes metrics auth",
			server:   Server{NoAuth: true, Prometheus: true},
			wantCode: http.StatusOK,
		},
		{
			name:     "no-auth with private-repos rejects empty username",
			server:   Server{NoAuth: true, Prometheus: true, PrivateRepos: true},
			wantCode: http.StatusUnauthorized,
		},

		// --prometheus with basic auth (htpasswd)
		{
			name:          "basic auth, no credentials",
			server:        Server{Prometheus: true},
			needsHtpasswd: true,
			wantCode:      http.StatusUnauthorized,
		},
		{
			name:          "basic auth, wrong password",
			server:        Server{Prometheus: true},
			needsHtpasswd: true,
			basicAuth:     &[2]string{"restic", "wrong"},
			wantCode:      http.StatusUnauthorized,
		},
		{
			name:          "basic auth, valid credentials",
			server:        Server{Prometheus: true},
			needsHtpasswd: true,
			basicAuth:     &[2]string{"restic", "test"},
			wantCode:      http.StatusOK,
		},

		// --prometheus with basic auth + --private-repos
		{
			name:          "basic auth, private-repos, non-metrics user rejected",
			server:        Server{Prometheus: true, PrivateRepos: true},
			needsHtpasswd: true,
			basicAuth:     &[2]string{"restic", "test"},
			wantCode:      http.StatusUnauthorized,
		},
		{
			name:          "basic auth, private-repos, metrics user accepted",
			server:        Server{Prometheus: true, PrivateRepos: true},
			needsHtpasswd: true,
			basicAuth:     &[2]string{"metrics", "test"},
			wantCode:      http.StatusOK,
		},

		// --prometheus with --proxy-auth-username
		{
			name:     "proxy auth, missing header",
			server:   Server{Prometheus: true, ProxyAuthUsername: "X-Remote-User"},
			wantCode: http.StatusUnauthorized,
		},
		{
			name:     "proxy auth, empty header",
			server:   Server{Prometheus: true, ProxyAuthUsername: "X-Remote-User"},
			headers:  map[string]string{"X-Remote-User": ""},
			wantCode: http.StatusUnauthorized,
		},
		{
			name:     "proxy auth, valid header",
			server:   Server{Prometheus: true, ProxyAuthUsername: "X-Remote-User"},
			headers:  map[string]string{"X-Remote-User": "someuser"},
			wantCode: http.StatusOK,
		},

		// --prometheus with --proxy-auth-username + --private-repos
		{
			name:     "proxy auth, private-repos, non-metrics user rejected",
			server:   Server{Prometheus: true, ProxyAuthUsername: "X-Remote-User", PrivateRepos: true},
			headers:  map[string]string{"X-Remote-User": "someuser"},
			wantCode: http.StatusUnauthorized,
		},
		{
			name:     "proxy auth, private-repos, metrics user accepted",
			server:   Server{Prometheus: true, ProxyAuthUsername: "X-Remote-User", PrivateRepos: true},
			headers:  map[string]string{"X-Remote-User": "metrics"},
			wantCode: http.StatusOK,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tempdir := t.TempDir()

			if tt.needsHtpasswd {
				if err := os.WriteFile(filepath.Join(tempdir, ".htpasswd"), []byte(htpasswdContent), 0644); err != nil {
					t.Fatal(err)
				}
			}

			srv := tt.server
			srv.Path = tempdir
			handler, err := NewHandler(&srv)
			if err != nil {
				t.Fatalf("NewHandler: %v", err)
			}

			req := httptest.NewRequest("GET", "/metrics", nil)
			for k, v := range tt.headers {
				req.Header.Set(k, v)
			}
			if tt.basicAuth != nil {
				req.SetBasicAuth(tt.basicAuth[0], tt.basicAuth[1])
			}

			rr := httptest.NewRecorder()
			handler.ServeHTTP(rr, req)

			if tt.wantCode == 0 {
				// prometheus disabled: body must not contain Prometheus metrics
				if strings.Contains(rr.Body.String(), "# HELP") {
					t.Error("expected no Prometheus metrics when --prometheus is disabled")
				}
				return
			}

			if rr.Code != tt.wantCode {
				t.Errorf("expected status %d, got %d", tt.wantCode, rr.Code)
			}
		})
	}
}
