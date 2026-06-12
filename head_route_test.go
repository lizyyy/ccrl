package restful

// Copyright 2024 Ernest Micklei. All rights reserved.
// Use of this source code is governed by a license
// that can be found in the LICENSE file.

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

// --- named handlers (no anonymous funcs so we don't shift the per-package func counter) ---

func headGetHandler(req *Request, resp *Response) {
	resp.AddHeader("X-Custom", "hello")
	io.WriteString(resp, "get-body")
}

func headExplicitHandler(req *Request, resp *Response) {
	resp.AddHeader("X-Custom", "explicit-head")
	resp.WriteHeader(http.StatusNoContent)
}

func headContainerFilter(req *Request, resp *Response, chain *FilterChain) {
	resp.AddHeader("X-Container", "yes")
	chain.ProcessFilter(req, resp)
}

func headServiceFilter(req *Request, resp *Response, chain *FilterChain) {
	resp.AddHeader("X-Service", "yes")
	chain.ProcessFilter(req, resp)
}

func headRouteFilter(req *Request, resp *Response, chain *FilterChain) {
	resp.AddHeader("X-Route", "yes")
	chain.ProcessFilter(req, resp)
}

func headAcceptedHandler(req *Request, resp *Response) {
	resp.WriteHeader(http.StatusAccepted)
	io.WriteString(resp, "accepted-body")
}

func headPostOnlyHandler(req *Request, resp *Response) {}

func headUserHandler(req *Request, resp *Response) {
	id := req.PathParameter("id")
	resp.AddHeader("X-User-Id", id)
	io.WriteString(resp, "user-"+id)
}

func headMethodHandler(req *Request, resp *Response) {
	resp.AddHeader("X-Method", req.Request.Method)
	io.WriteString(resp, "body")
}

func headShortCircuitFilter(req *Request, resp *Response, chain *FilterChain) {
	resp.WriteHeader(http.StatusUnauthorized)
	// intentionally not calling chain.ProcessFilter
}

// --- helpers ---

func setupHeadTest(autoHead bool) *Container {
	c := NewContainer()
	c.AutoHeadRoute(autoHead)
	ws := new(WebService).Path("/health")
	ws.Route(ws.GET("").To(headGetHandler))
	c.Add(ws)
	return c
}

func doHeadRequest(c *Container, method, path string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	req, _ := http.NewRequest(method, path, nil)
	req.Header.Set("Accept", "*/*")
	c.ServeHTTP(rec, req)
	return rec
}

// --- tests ---

func TestHeadFallbackToGet(t *testing.T) {
	c := setupHeadTest(true)
	rec := doHeadRequest(c, "HEAD", "/health")

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rec.Code)
	}
	if v := rec.Header().Get("X-Custom"); v != "hello" {
		t.Fatalf("expected X-Custom=hello, got %q", v)
	}
	if body := rec.Body.String(); body != "" {
		t.Fatalf("expected empty body for HEAD, got %q", body)
	}
}

func TestHeadFallbackDisabled(t *testing.T) {
	c := setupHeadTest(false)
	rec := doHeadRequest(c, "HEAD", "/health")

	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected status 405, got %d", rec.Code)
	}
}

func TestHeadDefaultDisabled(t *testing.T) {
	c := NewContainer()
	ws := new(WebService).Path("/health")
	ws.Route(ws.GET("").To(headGetHandler))
	c.Add(ws)

	rec := doHeadRequest(c, "HEAD", "/health")
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected status 405 by default, got %d", rec.Code)
	}
}

func TestExplicitHeadTakesPriority(t *testing.T) {
	c := NewContainer()
	c.AutoHeadRoute(true)
	ws := new(WebService).Path("/health")
	ws.Route(ws.GET("").To(headGetHandler))
	ws.Route(ws.HEAD("").To(headExplicitHandler))
	c.Add(ws)

	rec := doHeadRequest(c, "HEAD", "/health")

	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected status 204 from explicit HEAD, got %d", rec.Code)
	}
	if v := rec.Header().Get("X-Custom"); v != "explicit-head" {
		t.Fatalf("expected X-Custom=explicit-head, got %q", v)
	}
	if body := rec.Body.String(); body != "" {
		t.Fatalf("expected empty body, got %q", body)
	}
}

func TestHeadFallbackGetStillWorks(t *testing.T) {
	c := setupHeadTest(true)
	rec := doHeadRequest(c, "GET", "/health")

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rec.Code)
	}
	if body := rec.Body.String(); body != "get-body" {
		t.Fatalf("expected body %q, got %q", "get-body", body)
	}
}

func TestHeadFallbackWithFilters(t *testing.T) {
	c := NewContainer()
	c.AutoHeadRoute(true)
	c.Filter(headContainerFilter)

	ws := new(WebService).Path("/health")
	ws.Filter(headServiceFilter)
	ws.Route(ws.GET("").Filter(headRouteFilter).To(headGetHandler))
	c.Add(ws)

	rec := doHeadRequest(c, "HEAD", "/health")

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	for _, h := range []string{"X-Container", "X-Service", "X-Route"} {
		if v := rec.Header().Get(h); v != "yes" {
			t.Errorf("expected header %s=yes, got %q", h, v)
		}
	}
	if v := rec.Header().Get("X-Custom"); v != "hello" {
		t.Errorf("expected X-Custom=hello, got %q", v)
	}
	if body := rec.Body.String(); body != "" {
		t.Errorf("expected empty body, got %q", body)
	}
}

func TestHeadFallbackWithWriteHeader(t *testing.T) {
	c := NewContainer()
	c.AutoHeadRoute(true)
	ws := new(WebService).Path("/status")
	ws.Route(ws.GET("").To(headAcceptedHandler))
	c.Add(ws)

	rec := doHeadRequest(c, "HEAD", "/status")

	if rec.Code != http.StatusAccepted {
		t.Fatalf("expected 202, got %d", rec.Code)
	}
	if body := rec.Body.String(); body != "" {
		t.Fatalf("expected empty body, got %q", body)
	}
}

func TestHeadFallbackNoGetRoute(t *testing.T) {
	c := NewContainer()
	c.AutoHeadRoute(true)
	ws := new(WebService).Path("/health")
	ws.Route(ws.POST("").To(headPostOnlyHandler))
	c.Add(ws)

	rec := doHeadRequest(c, "HEAD", "/health")

	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405, got %d", rec.Code)
	}
}

func TestHeadFallbackPackageLevel(t *testing.T) {
	tearDown()
	AutoHeadRoute(true)
	defer AutoHeadRoute(false)

	ws := new(WebService).Path("/pkg")
	ws.Route(ws.GET("").To(headGetHandler))
	Add(ws)

	rec := httptest.NewRecorder()
	req, _ := http.NewRequest("HEAD", "/pkg", nil)
	req.Header.Set("Accept", "*/*")
	DefaultContainer.dispatch(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	if body := rec.Body.String(); body != "" {
		t.Fatalf("expected empty body, got %q", body)
	}
}

func TestHeadFallbackWithPathParam(t *testing.T) {
	c := NewContainer()
	c.AutoHeadRoute(true)
	ws := new(WebService).Path("/users")
	ws.Route(ws.GET("/{id}").To(headUserHandler))
	c.Add(ws)

	rec := doHeadRequest(c, "HEAD", "/users/42")

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	if v := rec.Header().Get("X-User-Id"); v != "42" {
		t.Fatalf("expected X-User-Id=42, got %q", v)
	}
	if body := rec.Body.String(); body != "" {
		t.Fatalf("expected empty body, got %q", body)
	}
}

func TestHeadFallbackMethodUnchanged(t *testing.T) {
	c := NewContainer()
	c.AutoHeadRoute(true)
	ws := new(WebService).Path("/check")
	ws.Route(ws.GET("").To(headMethodHandler))
	c.Add(ws)

	rec := doHeadRequest(c, "HEAD", "/check")

	if v := rec.Header().Get("X-Method"); v != "HEAD" {
		t.Fatalf("expected handler to see HEAD method, got %q", v)
	}
	if body := rec.Body.String(); body != "" {
		t.Fatalf("expected empty body, got %q", body)
	}
}

func TestHeadFallbackFilterShortCircuit(t *testing.T) {
	c := NewContainer()
	c.AutoHeadRoute(true)
	c.Filter(headShortCircuitFilter)
	ws := new(WebService).Path("/secure")
	ws.Route(ws.GET("").To(headGetHandler))
	c.Add(ws)

	rec := doHeadRequest(c, "HEAD", "/secure")

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rec.Code)
	}
	if body := rec.Body.String(); body != "" {
		t.Fatalf("expected empty body (short-circuit), got %q", body)
	}
}
