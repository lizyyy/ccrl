package restful

// Copyright 2013 Ernest Micklei. All rights reserved.
// Use of this source code is governed by a license
// that can be found in the LICENSE file.

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// Named handler functions are used (instead of inline closures) on purpose:
// RouteBuilder.Build derives the operation name via nameOfFunction, which mutates
// a package-global counter for anonymous ".func1" handlers. Using named handlers
// keeps that global state untouched (see TestAnonymousFuncNaming).

func headGetWritesBody(req *Request, resp *Response) {
	resp.Header().Set("X-Custom", "yes")
	resp.Header().Set(HEADER_ContentType, "text/plain")
	resp.WriteHeader(http.StatusOK)
	resp.Write([]byte("the body"))
}

func headGetWritesTeapot(req *Request, resp *Response) {
	resp.WriteHeader(http.StatusTeapot)
	resp.Write([]byte("teapot"))
}

func headGetMarksHandler(req *Request, resp *Response) {
	resp.Header().Set("X-Handler", "get")
	resp.WriteHeader(http.StatusOK)
	resp.Write([]byte("get body"))
}

func headExplicitHandler(req *Request, resp *Response) {
	resp.Header().Set("X-Handler", "head")
	resp.WriteHeader(http.StatusAccepted)
}

func headPostCreated(req *Request, resp *Response) {
	resp.WriteHeader(http.StatusCreated)
}

func headPlainGet(req *Request, resp *Response) {
	resp.WriteHeader(http.StatusOK)
	resp.Write([]byte("body"))
}

// headRequest dispatches a HEAD request to the given path on the container.
func headRequest(c *Container, path string) *httptest.ResponseRecorder {
	httpRequest, _ := http.NewRequest(http.MethodHead, "http://here.com"+path, nil)
	recorder := httptest.NewRecorder()
	c.dispatch(recorder, httpRequest)
	return recorder
}

// When the feature is disabled (the default), a HEAD on a GET-only route keeps
// the existing 405 Method Not Allowed behavior.
func TestHeadFromGet_DisabledReturns405(t *testing.T) {
	HeadFromGetEnabled = false

	c := NewContainer()
	ws := new(WebService).Path("/")
	ws.Route(ws.GET("/things").To(headPlainGet))
	c.Add(ws)

	recorder := headRequest(c, "/things")
	if got := recorder.Code; got != http.StatusMethodNotAllowed {
		t.Errorf("expected 405 when feature disabled, got %d", got)
	}
	if allow := recorder.Header().Get("Allow"); allow != "GET" {
		t.Errorf("expected Allow header to list GET, got %q", allow)
	}
}

// When enabled and no explicit HEAD route exists, a HEAD reuses the GET route's
// status code and response headers but writes no body.
func TestHeadFromGet_ReusesStatusAndHeadersWithoutBody(t *testing.T) {
	HeadFromGetEnabled = true
	defer func() { HeadFromGetEnabled = false }()

	c := NewContainer()
	ws := new(WebService).Path("/")
	ws.Route(ws.GET("/things").To(headGetWritesBody))
	c.Add(ws)

	// Control: the GET request returns a body.
	getRequest, _ := http.NewRequest(http.MethodGet, "http://here.com/things", nil)
	getRecorder := httptest.NewRecorder()
	c.dispatch(getRecorder, getRequest)
	if getRecorder.Body.String() != "the body" {
		t.Errorf("GET should return the body, got %q", getRecorder.Body.String())
	}

	// HEAD: same status and headers, but no body.
	recorder := headRequest(c, "/things")
	if recorder.Code != http.StatusOK {
		t.Errorf("expected 200 for HEAD reusing GET, got %d", recorder.Code)
	}
	if got := recorder.Header().Get("X-Custom"); got != "yes" {
		t.Errorf("expected GET header to be reused, got X-Custom=%q", got)
	}
	if got := recorder.Header().Get(HEADER_ContentType); got != "text/plain" {
		t.Errorf("expected Content-Type to be reused, got %q", got)
	}
	if recorder.Body.Len() != 0 {
		t.Errorf("expected empty body for HEAD, got %q", recorder.Body.String())
	}
}

// The status code written by the GET handler must be reflected on the HEAD response.
func TestHeadFromGet_CustomStatusIsReused(t *testing.T) {
	HeadFromGetEnabled = true
	defer func() { HeadFromGetEnabled = false }()

	c := NewContainer()
	ws := new(WebService).Path("/")
	ws.Route(ws.GET("/things").To(headGetWritesTeapot))
	c.Add(ws)

	recorder := headRequest(c, "/things")
	if recorder.Code != http.StatusTeapot {
		t.Errorf("expected status %d to be reused, got %d", http.StatusTeapot, recorder.Code)
	}
	if recorder.Body.Len() != 0 {
		t.Errorf("expected empty body for HEAD, got %q", recorder.Body.String())
	}
}

// An explicit HEAD route always takes precedence over the GET fallback.
func TestHeadFromGet_ExplicitHeadTakesPrecedence(t *testing.T) {
	HeadFromGetEnabled = true
	defer func() { HeadFromGetEnabled = false }()

	c := NewContainer()
	ws := new(WebService).Path("/")
	ws.Route(ws.GET("/things").To(headGetMarksHandler))
	ws.Route(ws.HEAD("/things").To(headExplicitHandler))
	c.Add(ws)

	recorder := headRequest(c, "/things")
	if recorder.Code != http.StatusAccepted {
		t.Errorf("explicit HEAD route should handle the request (expected 202), got %d", recorder.Code)
	}
	if got := recorder.Header().Get("X-Handler"); got != "head" {
		t.Errorf("explicit HEAD handler should run, got X-Handler=%q", got)
	}
	if recorder.Body.Len() != 0 {
		t.Errorf("explicit HEAD handler wrote no body, got %q", recorder.Body.String())
	}
}

// Filters on the reused GET route (and on the WebService) still run for the HEAD.
func TestHeadFromGet_FiltersStillRun(t *testing.T) {
	HeadFromGetEnabled = true
	defer func() { HeadFromGetEnabled = false }()

	c := NewContainer()
	ws := new(WebService).Path("/")
	ws.Filter(func(req *Request, resp *Response, chain *FilterChain) {
		resp.Header().Set("X-WS-Filter", "ran")
		chain.ProcessFilter(req, resp)
	})
	ws.Route(ws.GET("/things").
		Filter(func(req *Request, resp *Response, chain *FilterChain) {
			resp.Header().Set("X-Route-Filter", "ran")
			chain.ProcessFilter(req, resp)
		}).
		To(headPlainGet))
	c.Add(ws)

	recorder := headRequest(c, "/things")
	if recorder.Code != http.StatusOK {
		t.Errorf("expected 200 for HEAD reusing GET, got %d", recorder.Code)
	}
	if got := recorder.Header().Get("X-WS-Filter"); got != "ran" {
		t.Errorf("WebService filter should run for HEAD, got %q", got)
	}
	if got := recorder.Header().Get("X-Route-Filter"); got != "ran" {
		t.Errorf("route filter should run for HEAD, got %q", got)
	}
	if recorder.Body.Len() != 0 {
		t.Errorf("expected empty body for HEAD, got %q", recorder.Body.String())
	}
}

// The fallback only reuses GET routes; a path without a GET still returns 405.
func TestHeadFromGet_NoGetRouteStillReturns405(t *testing.T) {
	HeadFromGetEnabled = true
	defer func() { HeadFromGetEnabled = false }()

	c := NewContainer()
	ws := new(WebService).Path("/")
	ws.Route(ws.POST("/things").To(headPostCreated))
	c.Add(ws)

	recorder := headRequest(c, "/things")
	if recorder.Code != http.StatusMethodNotAllowed {
		t.Errorf("expected 405 when no GET route exists, got %d", recorder.Code)
	}
	if allow := recorder.Header().Get("Allow"); allow != "POST" {
		t.Errorf("expected Allow header to list POST, got %q", allow)
	}
}

// The behavior also applies when the (non-default) RouterJSR311 is used, since
// both routers share the same route detection.
func TestHeadFromGet_WorksWithJSR311Router(t *testing.T) {
	HeadFromGetEnabled = true
	defer func() { HeadFromGetEnabled = false }()

	c := NewContainer()
	c.Router(RouterJSR311{})
	ws := new(WebService).Path("/")
	ws.Route(ws.GET("/things").To(headGetWritesBody))
	c.Add(ws)

	recorder := headRequest(c, "/things")
	if recorder.Code != http.StatusOK {
		t.Errorf("expected 200 for HEAD reusing GET with JSR311, got %d", recorder.Code)
	}
	if got := recorder.Header().Get("X-Custom"); got != "yes" {
		t.Errorf("expected GET header to be reused with JSR311, got %q", got)
	}
	if recorder.Body.Len() != 0 {
		t.Errorf("expected empty body for HEAD with JSR311, got %q", recorder.Body.String())
	}
}
