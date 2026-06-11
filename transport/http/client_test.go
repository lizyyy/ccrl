package http_test

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"io/ioutil"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	httptransport "github.com/go-kit/kit/transport/http"
)

type TestResponse struct {
	Body   io.ReadCloser
	String string
}

func TestHTTPClient(t *testing.T) {
	var (
		testbody = "testbody"
		encode   = func(context.Context, *http.Request, interface{}) error { return nil }
		decode   = func(_ context.Context, r *http.Response) (interface{}, error) {
			buffer := make([]byte, len(testbody))
			r.Body.Read(buffer)
			return TestResponse{r.Body, string(buffer)}, nil
		}
		headers        = make(chan string, 1)
		headerKey      = "X-Foo"
		headerVal      = "abcde"
		afterHeaderKey = "X-The-Dude"
		afterHeaderVal = "Abides"
		afterVal       = ""
		afterFunc      = func(ctx context.Context, r *http.Response) context.Context {
			afterVal = r.Header.Get(afterHeaderKey)
			return ctx
		}
	)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		headers <- r.Header.Get(headerKey)
		w.Header().Set(afterHeaderKey, afterHeaderVal)
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(testbody))
	}))

	client := httptransport.NewClient(
		"GET",
		mustParse(server.URL),
		encode,
		decode,
		httptransport.ClientBefore(httptransport.SetRequestHeader(headerKey, headerVal)),
		httptransport.ClientAfter(afterFunc),
	)

	res, err := client.Endpoint()(context.Background(), struct{}{})
	if err != nil {
		t.Fatal(err)
	}

	var have string
	select {
	case have = <-headers:
	case <-time.After(time.Millisecond):
		t.Fatalf("timeout waiting for %s", headerKey)
	}
	// Check that Request Header was successfully received
	if want := headerVal; want != have {
		t.Errorf("want %q, have %q", want, have)
	}

	// Check that Response header set from server was received in SetClientAfter
	if want, have := afterVal, afterHeaderVal; want != have {
		t.Errorf("want %q, have %q", want, have)
	}

	// Check that the response was successfully decoded
	response, ok := res.(TestResponse)
	if !ok {
		t.Fatal("response should be TestResponse")
	}
	if want, have := testbody, response.String; want != have {
		t.Errorf("want %q, have %q", want, have)
	}

	// Check that response body was closed
	b := make([]byte, 1)
	_, err = response.Body.Read(b)
	if err == nil {
		t.Fatal("wanted error, got none")
	}
	if doNotWant, have := io.EOF, err; doNotWant == have {
		t.Errorf("do not want %q, have %q", doNotWant, have)
	}
}

func TestHTTPClientBufferedStream(t *testing.T) {
	// bodysize has a size big enought to make the resopnse.Body not an instant read
	// so if the response is cancelled it wount be all readed and the test would fail
	// The 6000 has not a particular meaning, it big enough to fulfill the usecase.
	const bodysize = 6000
	var (
		testbody = string(make([]byte, bodysize))
		encode   = func(context.Context, *http.Request, interface{}) error { return nil }
		decode   = func(_ context.Context, r *http.Response) (interface{}, error) {
			return TestResponse{r.Body, ""}, nil
		}
	)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(testbody))
	}))

	client := httptransport.NewClient(
		"GET",
		mustParse(server.URL),
		encode,
		decode,
		httptransport.BufferedStream(true),
	)

	res, err := client.Endpoint()(context.Background(), struct{}{})
	if err != nil {
		t.Fatal(err)
	}

	// Check that the response was successfully decoded
	response, ok := res.(TestResponse)
	if !ok {
		t.Fatal("response should be TestResponse")
	}
	defer response.Body.Close()
	// Faking work
	time.Sleep(time.Second * 1)

	// Check that response body was NOT closed
	b := make([]byte, len(testbody))
	_, err = response.Body.Read(b)
	if want, have := io.EOF, err; have != want {
		t.Fatalf("want %q, have %q", want, have)
	}
	if want, have := testbody, string(b); want != have {
		t.Errorf("want %q, have %q", want, have)
	}
}

func TestClientFinalizer(t *testing.T) {
	var (
		headerKey    = "X-Henlo-Lizer"
		headerVal    = "Helllo you stinky lizard"
		responseBody = "go eat a fly ugly\n"
		done         = make(chan struct{})
		encode       = func(context.Context, *http.Request, interface{}) error { return nil }
		decode       = func(_ context.Context, r *http.Response) (interface{}, error) {
			return TestResponse{r.Body, ""}, nil
		}
	)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set(headerKey, headerVal)
		w.Write([]byte(responseBody))
	}))
	defer server.Close()

	client := httptransport.NewClient(
		"GET",
		mustParse(server.URL),
		encode,
		decode,
		httptransport.ClientFinalizer(func(ctx context.Context, err error) {
			responseHeader := ctx.Value(httptransport.ContextKeyResponseHeaders).(http.Header)
			if want, have := headerVal, responseHeader.Get(headerKey); want != have {
				t.Errorf("%s: want %q, have %q", headerKey, want, have)
			}

			responseSize := ctx.Value(httptransport.ContextKeyResponseSize).(int64)
			if want, have := int64(len(responseBody)), responseSize; want != have {
				t.Errorf("response size: want %d, have %d", want, have)
			}

			close(done)
		}),
	)

	_, err := client.Endpoint()(context.Background(), struct{}{})
	if err != nil {
		t.Fatal(err)
	}

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("timeout waiting for finalizer")
	}
}

func TestEncodeJSONRequest(t *testing.T) {
	var header http.Header
	var body string

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, err := ioutil.ReadAll(r.Body)
		if err != nil && err != io.EOF {
			t.Fatal(err)
		}
		header = r.Header
		body = string(b)
	}))

	defer server.Close()

	serverURL, err := url.Parse(server.URL)

	if err != nil {
		t.Fatal(err)
	}

	client := httptransport.NewClient(
		"POST",
		serverURL,
		httptransport.EncodeJSONRequest,
		func(context.Context, *http.Response) (interface{}, error) { return nil, nil },
	).Endpoint()

	for _, test := range []struct {
		value interface{}
		body  string
	}{
		{nil, "null\n"},
		{12, "12\n"},
		{1.2, "1.2\n"},
		{true, "true\n"},
		{"test", "\"test\"\n"},
		{enhancedRequest{Foo: "foo"}, "{\"foo\":\"foo\"}\n"},
	} {
		if _, err := client(context.Background(), test.value); err != nil {
			t.Error(err)
			continue
		}

		if body != test.body {
			t.Errorf("%v: actual %#v, expected %#v", test.value, body, test.body)
		}
	}

	if _, err := client(context.Background(), enhancedRequest{Foo: "foo"}); err != nil {
		t.Fatal(err)
	}

	if _, ok := header["X-Edward"]; !ok {
		t.Fatalf("X-Edward value: actual %v, expected %v", nil, []string{"Snowden"})
	}

	if v := header.Get("X-Edward"); v != "Snowden" {
		t.Errorf("X-Edward string: actual %v, expected %v", v, "Snowden")
	}
}

func TestSetClient(t *testing.T) {
	var (
		encode = func(context.Context, *http.Request, interface{}) error { return nil }
		decode = func(_ context.Context, r *http.Response) (interface{}, error) {
			t, err := ioutil.ReadAll(r.Body)
			if err != nil {
				return nil, err
			}
			return string(t), nil
		}
	)

	testHttpClient := httpClientFunc(func(req *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK,
			Request:    req,
			Body:       ioutil.NopCloser(bytes.NewBufferString("hello, world!")),
		}, nil
	})

	client := httptransport.NewClient(
		"GET",
		&url.URL{},
		encode,
		decode,
		httptransport.SetClient(testHttpClient),
	).Endpoint()

	resp, err := client(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if r, ok := resp.(string); !ok || r != "hello, world!" {
		t.Fatal("Expected response to be 'hello, world!' string")
	}
}

func TestNewExplicitClient(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "%d", r.ContentLength)
	}))
	defer srv.Close()

	req := func(ctx context.Context, request interface{}) (*http.Request, error) {
		req, _ := http.NewRequest("POST", srv.URL, strings.NewReader(request.(string)))
		return req, nil
	}

	dec := func(_ context.Context, resp *http.Response) (response interface{}, err error) {
		buf, err := ioutil.ReadAll(resp.Body)
		resp.Body.Close()
		return string(buf), err
	}

	client := httptransport.NewExplicitClient(req, dec)

	request := "hello world"
	response, err := client.Endpoint()(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}

	if want, have := "11", response.(string); want != have {
		t.Fatalf("want %q, have %q", want, have)
	}
}

func mustParse(s string) *url.URL {
	u, err := url.Parse(s)
	if err != nil {
		panic(err)
	}
	return u
}

type enhancedRequest struct {
	Foo string `json:"foo"`
}

func (e enhancedRequest) Headers() http.Header { return http.Header{"X-Edward": []string{"Snowden"}} }

func TestClientFinalizerEncodeError(t *testing.T) {
	var (
		done       = make(chan struct{})
		encodeErr  = fmt.Errorf("encode failure")
		encode     = func(context.Context, *http.Request, interface{}) error { return encodeErr }
		decode     = func(_ context.Context, r *http.Response) (interface{}, error) { return nil, nil }
		method     = "POST"
		targetPath = "/api/v1/resource"
	)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("server should not be reached when encoding fails")
	}))
	defer server.Close()

	targetURL := mustParse(server.URL + targetPath)

	client := httptransport.NewClient(
		method,
		targetURL,
		encode,
		decode,
		httptransport.ClientFinalizer(func(ctx context.Context, err error) {
			defer close(done)

			// The error should be the encode error.
			if want, have := encodeErr, err; want != have {
				t.Errorf("error: want %v, have %v", want, have)
			}

			// Even though encoding failed, the finalizer should still have
			// access to the request method and path from the partially
			// constructed request.
			if want, have := method, ctx.Value(httptransport.ContextKeyRequestMethod); want != have {
				t.Errorf("request method: want %q, have %v", want, have)
			}
			if want, have := targetPath, ctx.Value(httptransport.ContextKeyRequestPath); want != have {
				t.Errorf("request path: want %q, have %v", want, have)
			}

			// Response-related context values should be absent since no
			// HTTP exchange happened.
			if v := ctx.Value(httptransport.ContextKeyResponseHeaders); v != nil {
				t.Errorf("response headers should be nil on encode error, got %v", v)
			}
			if v := ctx.Value(httptransport.ContextKeyResponseSize); v != nil {
				t.Errorf("response size should be nil on encode error, got %v", v)
			}
		}),
	)

	_, err := client.Endpoint()(context.Background(), struct{}{})
	if want, have := encodeErr, err; want != have {
		t.Fatalf("endpoint error: want %v, have %v", want, have)
	}

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("timeout waiting for finalizer")
	}
}

func TestClientFinalizerHTTPClientError(t *testing.T) {
	var (
		done       = make(chan struct{})
		doErr      = fmt.Errorf("http client transport error")
		encode     = func(context.Context, *http.Request, interface{}) error { return nil }
		decode     = func(_ context.Context, r *http.Response) (interface{}, error) { return nil, nil }
		method     = "GET"
		targetPath = "/api/v1/health"
	)

	targetURL := mustParse("http://unreachable.invalid" + targetPath)

	failingHTTPClient := httpClientFunc(func(req *http.Request) (*http.Response, error) {
		return nil, doErr
	})

	client := httptransport.NewClient(
		method,
		targetURL,
		encode,
		decode,
		httptransport.SetClient(failingHTTPClient),
		httptransport.ClientFinalizer(func(ctx context.Context, err error) {
			defer close(done)

			// The error should be the HTTP client error.
			if want, have := doErr, err; want != have {
				t.Errorf("error: want %v, have %v", want, have)
			}

			// The finalizer should have access to the full request context
			// since the request was successfully created.
			if want, have := method, ctx.Value(httptransport.ContextKeyRequestMethod); want != have {
				t.Errorf("request method: want %q, have %v", want, have)
			}
			if want, have := targetPath, ctx.Value(httptransport.ContextKeyRequestPath); want != have {
				t.Errorf("request path: want %q, have %v", want, have)
			}
			if want, have := "unreachable.invalid", ctx.Value(httptransport.ContextKeyRequestHost); want != have {
				t.Errorf("request host: want %q, have %v", want, have)
			}

			// Response context values should be absent.
			if v := ctx.Value(httptransport.ContextKeyResponseHeaders); v != nil {
				t.Errorf("response headers should be nil on HTTP client error, got %v", v)
			}
		}),
	)

	_, err := client.Endpoint()(context.Background(), struct{}{})
	if want, have := doErr, err; want != have {
		t.Fatalf("endpoint error: want %v, have %v", want, have)
	}

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("timeout waiting for finalizer")
	}
}

func TestClientFinalizerSuccessHasRequestContext(t *testing.T) {
	var (
		done       = make(chan struct{})
		headerKey  = "X-Finalizer-Test"
		headerVal  = "finalizer-value"
		encode     = func(context.Context, *http.Request, interface{}) error { return nil }
		decode     = func(_ context.Context, r *http.Response) (interface{}, error) { return nil, nil }
		method     = "GET"
		targetPath = "/api/v1/success"
	)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set(headerKey, headerVal)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	targetURL := mustParse(server.URL + targetPath)

	client := httptransport.NewClient(
		method,
		targetURL,
		encode,
		decode,
		httptransport.ClientFinalizer(func(ctx context.Context, err error) {
			defer close(done)

			if err != nil {
				t.Errorf("unexpected error: %v", err)
			}

			// Request context should be populated.
			if want, have := method, ctx.Value(httptransport.ContextKeyRequestMethod); want != have {
				t.Errorf("request method: want %q, have %v", want, have)
			}
			if want, have := targetPath, ctx.Value(httptransport.ContextKeyRequestPath); want != have {
				t.Errorf("request path: want %q, have %v", want, have)
			}

			// Response context should also be populated on success.
			responseHeader := ctx.Value(httptransport.ContextKeyResponseHeaders).(http.Header)
			if want, have := headerVal, responseHeader.Get(headerKey); want != have {
				t.Errorf("response header %s: want %q, have %q", headerKey, want, have)
			}
		}),
	)

	_, err := client.Endpoint()(context.Background(), struct{}{})
	if err != nil {
		t.Fatal(err)
	}

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("timeout waiting for finalizer")
	}
}

type httpClientFunc func(req *http.Request) (*http.Response, error)

func (f httpClientFunc) Do(req *http.Request) (*http.Response, error) {
	return f(req)
}
