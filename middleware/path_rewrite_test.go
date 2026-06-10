package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
)

// TestPathRewriteTopLevel verifies that PathRewrite works at the top level
// of a chi router (pre-existing behavior, must not regress).
func TestPathRewriteTopLevel(t *testing.T) {
	r := chi.NewRouter()
	r.Use(PathRewrite("/legacy", ""))

	r.Get("/foo", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("top-level-ok"))
	})

	ts := httptest.NewServer(r)
	defer ts.Close()

	if _, resp := testRequest(t, ts, "GET", "/legacy/foo", nil); resp != "top-level-ok" {
		t.Fatalf("expected 'top-level-ok', got %q", resp)
	}
}

// TestPathRewriteInRoute verifies that PathRewrite works inside a chi Route()
// sub-router. This is the primary bug-fix regression test: previously,
// PathRewrite only rewrote r.URL.Path but not rctx.RoutePath, so the
// sub-router's routing engine (which uses RoutePath) would 404.
func TestPathRewriteInRoute(t *testing.T) {
	r := chi.NewRouter()

	r.Route("/api", func(r chi.Router) {
		r.Use(PathRewrite("/legacy", ""))
		r.Get("/foo", func(w http.ResponseWriter, r *http.Request) {
			w.Write([]byte("sub-route-ok"))
		})
	})

	ts := httptest.NewServer(r)
	defer ts.Close()

	if _, resp := testRequest(t, ts, "GET", "/api/legacy/foo", nil); resp != "sub-route-ok" {
		t.Fatalf("expected 'sub-route-ok', got %q", resp)
	}
}

// TestPathRewriteInMount verifies that PathRewrite works inside a chi Mount()
// sub-router (Mount is the underlying mechanism that Route() uses).
func TestPathRewriteInMount(t *testing.T) {
	sub := chi.NewRouter()
	sub.Use(PathRewrite("/legacy", ""))
	sub.Get("/bar", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("mount-ok"))
	})

	r := chi.NewRouter()
	r.Mount("/svc", sub)

	ts := httptest.NewServer(r)
	defer ts.Close()

	if _, resp := testRequest(t, ts, "GET", "/svc/legacy/bar", nil); resp != "mount-ok" {
		t.Fatalf("expected 'mount-ok', got %q", resp)
	}
}

// TestPathRewriteNilContext verifies that PathRewrite does not panic when used
// outside a chi router (e.g. wrapping a plain net/http handler), and that the
// URL path rewrite still takes effect.
func TestPathRewriteNilContext(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/hello", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("stdlib-ok"))
	})

	// Wrap the plain mux with PathRewrite — no chi RouteContext in flight.
	ts := httptest.NewServer(PathRewrite("/old", "")(mux))
	defer ts.Close()

	if _, resp := testRequest(t, ts, "GET", "/old/hello", nil); resp != "stdlib-ok" {
		t.Fatalf("expected 'stdlib-ok', got %q", resp)
	}
}

// TestPathRewritePreservesURLPath verifies that downstream handlers always see
// the rewritten r.URL.Path, both at the top level and inside sub-routers.
func TestPathRewritePreservesURLPath(t *testing.T) {
	r := chi.NewRouter()

	r.Route("/api", func(r chi.Router) {
		r.Use(PathRewrite("/v1", ""))
		r.Get("/items", func(w http.ResponseWriter, r *http.Request) {
			// Downstream handler reads r.URL.Path directly.
			w.Write([]byte("path=" + r.URL.Path))
		})
	})

	ts := httptest.NewServer(r)
	defer ts.Close()

	_, resp := testRequest(t, ts, "GET", "/api/v1/items", nil)
	if resp != "path=/api/items" {
		t.Fatalf("expected downstream r.URL.Path='/api/items', got %q", resp)
	}
}
