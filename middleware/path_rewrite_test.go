package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
)

func TestPathRewrite_TopLevel(t *testing.T) {
	r := chi.NewRouter()
	r.Use(PathRewrite("/legacy", ""))
	r.Get("/users", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("ok"))
	})

	ts := httptest.NewServer(r)
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/legacy/users")
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != 200 {
		t.Fatalf("top-level rewrite: expected 200, got %d", resp.StatusCode)
	}
}

func TestPathRewrite_Subrouter_Route(t *testing.T) {
	r := chi.NewRouter()
	r.Route("/api", func(r chi.Router) {
		r.Use(PathRewrite("/legacy", ""))
		r.Get("/users", func(w http.ResponseWriter, r *http.Request) {
			w.Write([]byte("ok"))
		})
	})

	ts := httptest.NewServer(r)
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/api/legacy/users")
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != 200 {
		t.Fatalf("subrouter (Route) rewrite: expected 200, got %d", resp.StatusCode)
	}
}

func TestPathRewrite_Subrouter_Mount(t *testing.T) {
	sub := chi.NewRouter()
	sub.Use(PathRewrite("/legacy", ""))
	sub.Get("/users", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("ok"))
	})

	r := chi.NewRouter()
	r.Mount("/api", sub)

	ts := httptest.NewServer(r)
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/api/legacy/users")
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != 200 {
		t.Fatalf("subrouter (Mount) rewrite: expected 200, got %d", resp.StatusCode)
	}
}

func TestPathRewrite_NonChiHandler(t *testing.T) {
	// PathRewrite used with a plain net/http handler must not panic.
	handler := PathRewrite("/old", "/new")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(r.URL.Path))
	}))

	ts := httptest.NewServer(handler)
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/old/page")
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != 200 {
		t.Fatalf("non-chi handler: expected 200, got %d", resp.StatusCode)
	}
}
