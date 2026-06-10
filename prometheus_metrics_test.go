package restserver

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

// newTestHtpasswdDir creates a temporary directory containing a .htpasswd file
// with entries for users "metrics" and "regular", both using password "test".
// It returns the directory path and a cleanup function.
func newTestHtpasswdDir(t *testing.T) (string, func()) {
	t.Helper()
	dir, err := os.MkdirTemp("", "rest-server-prom-test-")
	if err != nil {
		t.Fatal(err)
	}
	// bcrypt hash of "test" (same hash used in htpasswd_test.go)
	const bcryptTestHash = "$2y$05$z/OEmNQamd6m6LSegUErh.r/Owk9Xwmc5lxDheIuHY2Z7XiS6FtJm"
	content := "metrics:" + bcryptTestHash + "\nregular:" + bcryptTestHash + "\n"
	if err := os.WriteFile(filepath.Join(dir, ".htpasswd"), []byte(content), 0644); err != nil {
		os.RemoveAll(dir)
		t.Fatal(err)
	}
	return dir, func() { os.RemoveAll(dir) }
}

func TestPrometheusMetricsAuth(t *testing.T) {
	tests := []struct {
		name string

		// Server configuration
		noAuth              bool
		prometheus          bool
		prometheusNoAuth    bool
		privateRepos        bool
		proxyAuthUsername    string

		// Request setup
		noCredentials  bool   // do not set any auth on the request
		basicUser      string // if non-empty, set basic auth with this user
		basicPassword  string
		proxyUser      string // if non-empty, set proxy header with this value

		wantCode int
	}{
		// ── --prometheus disabled ──────────────────────────────────
		{
			name:       "prometheus disabled, no auth",
			prometheus: false,
			noAuth:     true,
			wantCode:   http.StatusNotFound, // route not registered, falls through to "/"
		},

		// ── --prometheus-no-auth ───────────────────────────────────
		{
			name:             "prometheus no-auth, no credentials",
			prometheus:       true,
			prometheusNoAuth: true,
			noCredentials:    true,
			wantCode:         http.StatusOK,
		},
		{
			name:              "prometheus no-auth ignores private-repos",
			prometheus:        true,
			prometheusNoAuth:  true,
			privateRepos:      true,
			noCredentials:     true,
			wantCode:          http.StatusOK, // PrometheusNoAuth bypasses all auth
		},
		{
			name:              "prometheus no-auth with proxy auth header still open",
			prometheus:        true,
			prometheusNoAuth:  true,
			proxyAuthUsername: "X-Remote-User",
			noCredentials:     true,
			wantCode:          http.StatusOK,
		},

		// ── NoAuth mode (auth disabled) ────────────────────────────
		{
			name:       "no-auth without private-repos",
			prometheus: true,
			noAuth:     true,
			wantCode:   http.StatusOK, // checkAuth passes with username=""
		},
		{
			name:         "no-auth with private-repos requires metrics user",
			prometheus:   true,
			noAuth:       true,
			privateRepos: true,
			wantCode:     http.StatusUnauthorized, // username="" != "metrics"
		},

		// ── Basic auth (htpasswd) ──────────────────────────────────
		{
			name:          "basic auth, valid user, no private-repos",
			prometheus:    true,
			basicUser:     "regular",
			basicPassword: "test",
			wantCode:      http.StatusOK,
		},
		{
			name:          "basic auth, wrong password",
			prometheus:    true,
			basicUser:     "regular",
			basicPassword: "wrong",
			wantCode:      http.StatusUnauthorized,
		},
		{
			name:          "basic auth, unknown user",
			prometheus:    true,
			basicUser:     "ghost",
			basicPassword: "test",
			wantCode:      http.StatusUnauthorized,
		},
		{
			name:            "basic auth, no credentials sent",
			prometheus:      true,
			noCredentials:   true,
			wantCode:        http.StatusUnauthorized,
		},
		{
			name:          "basic auth, metrics user, private-repos",
			prometheus:    true,
			privateRepos:  true,
			basicUser:     "metrics",
			basicPassword: "test",
			wantCode:      http.StatusOK,
		},
		{
			name:          "basic auth, non-metrics user, private-repos",
			prometheus:    true,
			privateRepos:  true,
			basicUser:     "regular",
			basicPassword: "test",
			wantCode:      http.StatusUnauthorized, // username="regular" != "metrics"
		},

		// ── Proxy auth (--proxy-auth-username) ─────────────────────
		{
			name:              "proxy auth, valid user, no private-repos",
			prometheus:        true,
			proxyAuthUsername: "X-Remote-User",
			proxyUser:         "regular",
			wantCode:          http.StatusOK,
		},
		{
			name:              "proxy auth, missing header",
			prometheus:        true,
			proxyAuthUsername: "X-Remote-User",
			noCredentials:     true,
			wantCode:          http.StatusUnauthorized,
		},
		{
			name:              "proxy auth, empty header value",
			prometheus:        true,
			proxyAuthUsername: "X-Remote-User",
			proxyUser:         "",
			wantCode:          http.StatusUnauthorized,
		},
		{
			name:              "proxy auth, metrics user, private-repos",
			prometheus:        true,
			privateRepos:      true,
			proxyAuthUsername: "X-Remote-User",
			proxyUser:         "metrics",
			wantCode:          http.StatusOK,
		},
		{
			name:              "proxy auth, non-metrics user, private-repos",
			prometheus:        true,
			privateRepos:      true,
			proxyAuthUsername: "X-Remote-User",
			proxyUser:         "regular",
			wantCode:          http.StatusUnauthorized,
		},

		// ── Cross-cutting: basic auth ignored when proxy auth set ──
		{
			name:              "proxy auth set but basic auth sent, header missing",
			prometheus:        true,
			proxyAuthUsername: "X-Remote-User",
			basicUser:         "regular",
			basicPassword:     "test",
			wantCode:          http.StatusUnauthorized, // proxy auth ignores basic auth header
		},
		{
			name:              "proxy auth set, basic auth sent, proxy header present",
			prometheus:        true,
			proxyAuthUsername: "X-Remote-User",
			basicUser:         "ignored",
			basicPassword:     "ignored",
			proxyUser:         "regular",
			wantCode:          http.StatusOK, // proxy header takes precedence
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Set up a temporary directory with an htpasswd file.
			// NewHandler requires this when NoAuth=false and ProxyAuthUsername="".
			dir, cleanup := newTestHtpasswdDir(t)
			defer cleanup()

			srv := &Server{
				Path:                dir,
				NoAuth:              tt.noAuth,
				Prometheus:          tt.prometheus,
				PrometheusNoAuth:    tt.prometheusNoAuth,
				PrivateRepos:        tt.privateRepos,
				ProxyAuthUsername:   tt.proxyAuthUsername,
			}

			handler, err := NewHandler(srv)
			if err != nil {
				t.Fatalf("NewHandler: %v", err)
			}

			req := httptest.NewRequest("GET", "/metrics", nil)

			if !tt.noCredentials {
				if tt.proxyAuthUsername != "" {
					req.Header.Set(tt.proxyAuthUsername, tt.proxyUser)
				} else if tt.basicUser != "" {
					req.SetBasicAuth(tt.basicUser, tt.basicPassword)
				}
			}

			rr := httptest.NewRecorder()
			handler.ServeHTTP(rr, req)

			if rr.Code != tt.wantCode {
				t.Errorf("GET /metrics: want status %d, got %d (body: %q)",
					tt.wantCode, rr.Code, rr.Body.String())
			}
		})
	}
}
