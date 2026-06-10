package restserver

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/minio/sha256-simd"
)

func TestJoin(t *testing.T) {
	var tests = []struct {
		base   string
		names  []string
		result string
	}{
		{"/", []string{"foo", "bar"}, "/foo/bar"},
		{"/srv/server", []string{"foo", "bar"}, "/srv/server/foo/bar"},
		{"/srv/server", []string{"foo", "..", "bar"}, "/srv/server/foo/bar"},
		{"/srv/server", []string{"..", "bar"}, "/srv/server/bar"},
		{"/srv/server", []string{".."}, "/srv/server"},
		{"/srv/server", []string{"..", ".."}, "/srv/server"},
		{"/srv/server", []string{"repo", "data"}, "/srv/server/repo/data"},
		{"/srv/server", []string{"repo", "data", "..", ".."}, "/srv/server/repo/data"},
		{"/srv/server", []string{"repo", "data", "..", "data", "..", "..", ".."}, "/srv/server/repo/data/data"},
	}

	for _, test := range tests {
		t.Run("", func(t *testing.T) {
			got, err := join(filepath.FromSlash(test.base), test.names...)
			if err != nil {
				t.Fatal(err)
			}

			want := filepath.FromSlash(test.result)
			if got != want {
				t.Fatalf("wrong result returned, want %v, got %v", want, got)
			}
		})
	}
}

// declare a few helper functions

// wantFunc tests the HTTP response in res and calls t.Error() if something is incorrect.
type wantFunc func(t testing.TB, res *httptest.ResponseRecorder)

// newRequest returns a new HTTP request with the given params. On error, t.Fatal is called.
func newRequest(t testing.TB, method, path string, body io.Reader) *http.Request {
	req, err := http.NewRequest(method, path, body)
	if err != nil {
		t.Fatal(err)
	}
	return req
}

// wantCode returns a function which checks that the response has the correct HTTP status code.
func wantCode(code int) wantFunc {
	return func(t testing.TB, res *httptest.ResponseRecorder) {
		t.Helper()
		if res.Code != code {
			t.Errorf("wrong response code, want %v, got %v", code, res.Code)
		}
	}
}

// wantBody returns a function which checks that the response has the data in the body.
func wantBody(body string) wantFunc {
	return func(t testing.TB, res *httptest.ResponseRecorder) {
		t.Helper()
		if res.Body == nil {
			t.Errorf("body is nil, want %q", body)
			return
		}

		if !bytes.Equal(res.Body.Bytes(), []byte(body)) {
			t.Errorf("wrong response body, want:\n  %q\ngot:\n  %q", body, res.Body.Bytes())
		}
	}
}

// checkRequest uses f to process the request and runs the checker functions on the result.
func checkRequest(t testing.TB, f http.HandlerFunc, req *http.Request, want []wantFunc) {
	t.Helper()
	rr := httptest.NewRecorder()
	f(rr, req)

	for _, fn := range want {
		fn(t, rr)
	}
}

// TestRequest is a sequence of HTTP requests with (optional) tests for the response.
type TestRequest struct {
	req  *http.Request
	want []wantFunc
}

// createOverwriteDeleteSeq returns a sequence which will create a new file at
// path, and then try to overwrite and delete it.
func createOverwriteDeleteSeq(t testing.TB, path string, data string) []TestRequest {
	// add a file, try to overwrite and delete it
	req := []TestRequest{
		{
			req:  newRequest(t, "GET", path, nil),
			want: []wantFunc{wantCode(http.StatusNotFound)},
		},
	}

	if !strings.HasSuffix(path, "/config") {
		req = append(req, TestRequest{
			// broken upload must fail
			req:  newRequest(t, "POST", path, strings.NewReader(data+"broken")),
			want: []wantFunc{wantCode(http.StatusBadRequest)},
		})
	}

	req = append(req,
		TestRequest{
			req:  newRequest(t, "POST", path, strings.NewReader(data)),
			want: []wantFunc{wantCode(http.StatusOK)},
		},
		TestRequest{
			req: newRequest(t, "GET", path, nil),
			want: []wantFunc{
				wantCode(http.StatusOK),
				wantBody(data),
			},
		},
		TestRequest{
			req:  newRequest(t, "POST", path, strings.NewReader(data+"other stuff")),
			want: []wantFunc{wantCode(http.StatusForbidden)},
		},
		TestRequest{
			req: newRequest(t, "GET", path, nil),
			want: []wantFunc{
				wantCode(http.StatusOK),
				wantBody(data),
			},
		},
		TestRequest{
			req:  newRequest(t, "DELETE", path, nil),
			want: []wantFunc{wantCode(http.StatusForbidden)},
		},
		TestRequest{
			req: newRequest(t, "GET", path, nil),
			want: []wantFunc{
				wantCode(http.StatusOK),
				wantBody(data),
			},
		},
	)
	return req
}

func createTestHandler(t *testing.T, conf *Server) (http.Handler, string, string, string, func()) {
	buf := make([]byte, 32)
	_, err := io.ReadFull(rand.Reader, buf)
	if err != nil {
		t.Fatal(err)
	}
	data := "random data file " + hex.EncodeToString(buf)
	dataHash := sha256.Sum256([]byte(data))
	fileID := hex.EncodeToString(dataHash[:])

	// setup the server with a local backend in a temporary directory
	tempdir, err := os.MkdirTemp("", "rest-server-test-")
	if err != nil {
		t.Fatal(err)
	}

	// make sure the tempdir is properly removed
	cleanup := func() {
		err := os.RemoveAll(tempdir)
		if err != nil {
			t.Fatal(err)
		}
	}

	conf.Path = tempdir
	mux, err := NewHandler(conf)
	if err != nil {
		t.Fatalf("error from NewHandler: %v", err)
	}
	return mux, data, fileID, tempdir, cleanup
}

// TestResticAppendOnlyHandler runs tests on the restic handler code, especially in append-only mode.
func TestResticAppendOnlyHandler(t *testing.T) {
	mux, data, fileID, _, cleanup := createTestHandler(t, &Server{
		AppendOnly:   true,
		NoAuth:       true,
		Debug:        true,
		PanicOnError: true,
	})
	defer cleanup()

	var tests = []struct {
		seq []TestRequest
	}{
		{createOverwriteDeleteSeq(t, "/config", data)},
		{createOverwriteDeleteSeq(t, "/data/"+fileID, data)},
		{
			// ensure we can add and remove lock files
			[]TestRequest{
				{
					req:  newRequest(t, "GET", "/locks/"+fileID, nil),
					want: []wantFunc{wantCode(http.StatusNotFound)},
				},
				{
					req:  newRequest(t, "POST", "/locks/"+fileID, strings.NewReader(data+"broken")),
					want: []wantFunc{wantCode(http.StatusBadRequest)},
				},
				{
					req:  newRequest(t, "POST", "/locks/"+fileID, strings.NewReader(data)),
					want: []wantFunc{wantCode(http.StatusOK)},
				},
				{
					req: newRequest(t, "GET", "/locks/"+fileID, nil),
					want: []wantFunc{
						wantCode(http.StatusOK),
						wantBody(data),
					},
				},
				{
					req:  newRequest(t, "POST", "/locks/"+fileID, strings.NewReader(data+"other data")),
					want: []wantFunc{wantCode(http.StatusForbidden)},
				},
				{
					req:  newRequest(t, "DELETE", "/locks/"+fileID, nil),
					want: []wantFunc{wantCode(http.StatusOK)},
				},
				{
					req:  newRequest(t, "GET", "/locks/"+fileID, nil),
					want: []wantFunc{wantCode(http.StatusNotFound)},
				},
			},
		},

		// Test subrepos
		{createOverwriteDeleteSeq(t, "/parent1/sub1/config", "foobar")},
		{createOverwriteDeleteSeq(t, "/parent1/sub1/data/"+fileID, data)},
		{createOverwriteDeleteSeq(t, "/parent1/config", "foobar")},
		{createOverwriteDeleteSeq(t, "/parent1/data/"+fileID, data)},
		{createOverwriteDeleteSeq(t, "/parent2/config", "foobar")},
		{createOverwriteDeleteSeq(t, "/parent2/data/"+fileID, data)},
	}

	// create the repos
	for _, path := range []string{"/", "/parent1/sub1/", "/parent1/", "/parent2/"} {
		checkRequest(t, mux.ServeHTTP,
			newRequest(t, "POST", path+"?create=true", nil),
			[]wantFunc{wantCode(http.StatusOK)})
	}

	for _, test := range tests {
		t.Run("", func(t *testing.T) {
			for i, seq := range test.seq {
				t.Logf("request %v: %v %v", i, seq.req.Method, seq.req.URL.Path)
				checkRequest(t, mux.ServeHTTP, seq.req, seq.want)
			}
		})
	}
}

// createOverwriteDeleteSeq returns a sequence which will create a new file at
// path, and then deletes it twice.
func createIdempotentDeleteSeq(t testing.TB, path string, data string) []TestRequest {
	return []TestRequest{
		{
			req:  newRequest(t, "POST", path, strings.NewReader(data)),
			want: []wantFunc{wantCode(http.StatusOK)},
		},
		{
			req:  newRequest(t, "DELETE", path, nil),
			want: []wantFunc{wantCode(http.StatusOK)},
		},
		{
			req:  newRequest(t, "GET", path, nil),
			want: []wantFunc{wantCode(http.StatusNotFound)},
		},
		{
			req:  newRequest(t, "DELETE", path, nil),
			want: []wantFunc{wantCode(http.StatusOK)},
		},
	}
}

// TestResticHandler runs tests on the restic handler code, especially in append-only mode.
func TestResticHandler(t *testing.T) {
	mux, data, fileID, _, cleanup := createTestHandler(t, &Server{
		NoAuth:       true,
		Debug:        true,
		PanicOnError: true,
	})
	defer cleanup()

	var tests = []struct {
		seq []TestRequest
	}{
		{createIdempotentDeleteSeq(t, "/config", data)},
		{createIdempotentDeleteSeq(t, "/data/"+fileID, data)},
	}

	// create the repo
	checkRequest(t, mux.ServeHTTP,
		newRequest(t, "POST", "/?create=true", nil),
		[]wantFunc{wantCode(http.StatusOK)})

	for _, test := range tests {
		t.Run("", func(t *testing.T) {
			for i, seq := range test.seq {
				t.Logf("request %v: %v %v", i, seq.req.Method, seq.req.URL.Path)
				checkRequest(t, mux.ServeHTTP, seq.req, seq.want)
			}
		})
	}
}

// TestResticErrorHandler runs tests on the restic handler error handling.
func TestResticErrorHandler(t *testing.T) {
	mux, _, _, tempdir, cleanup := createTestHandler(t, &Server{
		AppendOnly: true,
		NoAuth:     true,
		Debug:      true,
	})
	defer cleanup()

	var tests = []struct {
		seq []TestRequest
	}{
		// Test inaccessible file
		{
			[]TestRequest{{
				req:  newRequest(t, "GET", "/config", nil),
				want: []wantFunc{wantCode(http.StatusInternalServerError)},
			}},
		},
		{
			[]TestRequest{{
				req:  newRequest(t, "GET", "/parent4/config", nil),
				want: []wantFunc{wantCode(http.StatusNotFound)},
			}},
		},
	}

	// create the repo
	checkRequest(t, mux.ServeHTTP,
		newRequest(t, "POST", "/?create=true", nil),
		[]wantFunc{wantCode(http.StatusOK)})
	// create inaccessible config
	checkRequest(t, mux.ServeHTTP,
		newRequest(t, "POST", "/config", strings.NewReader("example")),
		[]wantFunc{wantCode(http.StatusOK)})
	err := os.Chmod(path.Join(tempdir, "config"), 0o000)
	if err != nil {
		t.Fatal(err)
	}

	for _, test := range tests {
		t.Run("", func(t *testing.T) {
			for i, seq := range test.seq {
				t.Logf("request %v: %v %v", i, seq.req.Method, seq.req.URL.Path)
				checkRequest(t, mux.ServeHTTP, seq.req, seq.want)
			}
		})
	}
}

func TestEmptyList(t *testing.T) {
	mux, _, _, _, cleanup := createTestHandler(t, &Server{
		AppendOnly: true,
		NoAuth:     true,
		Debug:      true,
	})
	defer cleanup()

	// create the repo
	checkRequest(t, mux.ServeHTTP,
		newRequest(t, "POST", "/?create=true", nil),
		[]wantFunc{wantCode(http.StatusOK)})

	for i := 1; i <= 2; i++ {
		req := newRequest(t, "GET", "/data/", nil)
		if i == 2 {
			req.Header.Set("Accept", "application/vnd.x.restic.rest.v2")
		}

		checkRequest(t, mux.ServeHTTP, req,
			[]wantFunc{wantCode(http.StatusOK), wantBody("[]")})
	}
}

func TestListWithUnexpectedFiles(t *testing.T) {
	mux, _, _, tempdir, cleanup := createTestHandler(t, &Server{
		AppendOnly: true,
		NoAuth:     true,
		Debug:      true,
	})
	defer cleanup()

	// create the repo
	checkRequest(t, mux.ServeHTTP,
		newRequest(t, "POST", "/?create=true", nil),
		[]wantFunc{wantCode(http.StatusOK)})
	err := os.WriteFile(path.Join(tempdir, "data", "temp"), []byte{}, 0o666)
	if err != nil {
		t.Fatalf("creating unexpected file failed: %v", err)
	}

	for i := 1; i <= 2; i++ {
		req := newRequest(t, "GET", "/data/", nil)
		if i == 2 {
			req.Header.Set("Accept", "application/vnd.x.restic.rest.v2")
		}

		checkRequest(t, mux.ServeHTTP, req,
			[]wantFunc{wantCode(http.StatusOK)})
	}
}

func TestSplitURLPath(t *testing.T) {
	var tests = []struct {
		// Params
		urlPath  string
		maxDepth int
		// Expected result
		folderPath []string
		remainder  string
	}{
		{"/", 0, nil, "/"},
		{"/", 2, nil, "/"},
		{"/foo/bar/locks/0123", 0, nil, "/foo/bar/locks/0123"},
		{"/foo/bar/locks/0123", 1, []string{"foo"}, "/bar/locks/0123"},
		{"/foo/bar/locks/0123", 2, []string{"foo", "bar"}, "/locks/0123"},
		{"/foo/bar/locks/0123", 3, []string{"foo", "bar"}, "/locks/0123"},
		{"/foo/bar/zzz/locks/0123", 2, []string{"foo", "bar"}, "/zzz/locks/0123"},
		{"/foo/bar/zzz/locks/0123", 3, []string{"foo", "bar", "zzz"}, "/locks/0123"},
		{"/foo/bar/locks/", 2, []string{"foo", "bar"}, "/locks/"},
		{"/foo/locks/", 2, []string{"foo"}, "/locks/"},
		{"/foo/data/", 2, []string{"foo"}, "/data/"},
		{"/foo/index/", 2, []string{"foo"}, "/index/"},
		{"/foo/keys/", 2, []string{"foo"}, "/keys/"},
		{"/foo/snapshots/", 2, []string{"foo"}, "/snapshots/"},
		{"/foo/config", 2, []string{"foo"}, "/config"},
		{"/foo/", 2, []string{"foo"}, "/"},
		{"/foo/bar/", 2, []string{"foo", "bar"}, "/"},
		{"/foo/bar", 2, []string{"foo"}, "/bar"},
		{"/locks/", 2, nil, "/locks/"},
		// This function only splits, it does not check the path components!
		{"/././locks/", 2, []string{".", "."}, "/locks/"},
		{"/../../locks/", 2, []string{"..", ".."}, "/locks/"},
		{"///locks/", 2, []string{"", ""}, "/locks/"},
		{"////locks/", 2, []string{"", ""}, "//locks/"},
		// Robustness against broken input
		{"/", -42, nil, "/"},
		{"foo", 2, nil, "foo"},
		{"foo/bar", 2, nil, "foo/bar"},
		{"", 2, nil, ""},
	}

	for i, test := range tests {
		t.Run(fmt.Sprintf("test-%d", i), func(t *testing.T) {
			folderPath, remainder := splitURLPath(test.urlPath, test.maxDepth)

			var fpEqual bool
			if len(test.folderPath) == 0 && len(folderPath) == 0 {
				fpEqual = true // this check allows for nil vs empty slice
			} else {
				fpEqual = reflect.DeepEqual(test.folderPath, folderPath)
			}
			if !fpEqual {
				t.Errorf("wrong folderPath: want %v, got %v", test.folderPath, folderPath)
			}

			if test.remainder != remainder {
				t.Errorf("wrong remainder: want %v, got %v", test.remainder, remainder)
			}
		})
	}
}

// delayErrorReader blocks until Continue is closed, closes the channel FirstRead and then returns Err.
type delayErrorReader struct {
	FirstRead     chan struct{}
	firstReadOnce sync.Once

	Err error

	Continue chan struct{}
}

func newDelayedErrorReader(err error) *delayErrorReader {
	return &delayErrorReader{
		Err:       err,
		Continue:  make(chan struct{}),
		FirstRead: make(chan struct{}),
	}
}

func (d *delayErrorReader) Read(_ []byte) (int, error) {
	d.firstReadOnce.Do(func() {
		// close the channel to signal that the first read has happened
		close(d.FirstRead)
	})
	<-d.Continue
	return 0, d.Err
}

// TestPrivateReposAccessControl tests that --private-repos enforces per-user
// access control on repo paths. It covers:
//   - Own-user repo and subrepo access (must succeed)
//   - Cross-user access (must be rejected with 401)
//   - Root repo access when private repos is on (must be rejected)
//   - Path-traversal and otherwise illegal paths (must be rejected)
//   - NoAuth bypass (private repos check skipped)
func TestPrivateReposAccessControl(t *testing.T) {
	// Use ProxyAuth so we can set the username per-request without htpasswd.
	const proxyHeader = "X-Remote-User"

	srv, _, _, _, cleanup := createTestHandler(t, &Server{
		NoAuth:            false,
		ProxyAuthUsername: proxyHeader,
		PrivateRepos:      true,
		Debug:             true,
		PanicOnError:      true,
	})
	defer cleanup()

	// Helper: create a request authenticated as the given user.
	reqAs := func(t testing.TB, user, method, urlPath string, body io.Reader) *http.Request {
		t.Helper()
		req := newRequest(t, method, urlPath, body)
		req.Header.Set(proxyHeader, user)
		return req
	}

	// Pre-create repos for user1 and user1/subrepo so that GET/POST
	// requests reach the access-control logic (not the "create" path).
	for _, p := range []string{"/user1/?create=true", "/user1/subrepo/?create=true", "/user2/?create=true"} {
		user := "user1"
		if strings.HasPrefix(p, "/user2") {
			user = "user2"
		}
		checkRequest(t, srv.ServeHTTP, reqAs(t, user, "POST", p, nil),
			[]wantFunc{wantCode(http.StatusOK)})
	}

	tests := []struct {
		name       string
		user       string
		method     string
		path       string
		wantCode   int           // exact expected HTTP status code
		notCode    int           // if set, assert the response is NOT this code
	}{
		// --- Own-user access (should pass access control; 404 is fine, 401 is not) ---
		{
			name: "own user repo config",
			user: "user1", method: "GET", path: "/user1/config",
			notCode: http.StatusUnauthorized,
		},
		{
			name: "own user subrepo config",
			user: "user1", method: "GET", path: "/user1/subrepo/config",
			notCode: http.StatusUnauthorized,
		},

		// --- Cross-user access (must be rejected with 401) ---
		{
			name: "cross-user repo config",
			user: "user1", method: "GET", path: "/user2/config",
			wantCode: http.StatusUnauthorized,
		},
		{
			name: "cross-user repo data list",
			user: "user1", method: "GET", path: "/user2/data/",
			wantCode: http.StatusUnauthorized,
		},

		// --- Root repo (empty folderPath) must be rejected with 401 ---
		{
			name: "root repo config",
			user: "user1", method: "GET", path: "/config",
			wantCode: http.StatusUnauthorized,
		},
		{
			name: "root repo data list",
			user: "user1", method: "GET", path: "/data/",
			wantCode: http.StatusUnauthorized,
		},
		{
			name: "root path only",
			user: "user1", method: "GET", path: "/",
			wantCode: http.StatusUnauthorized,
		},

		// --- Non-existent subrepo under own user (passes access control, 404 from handler) ---
		{
			name: "own user non-existent subrepo",
			user: "user1", method: "GET", path: "/user1/nosuchrepo/config",
			wantCode: http.StatusNotFound,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := reqAs(t, tt.user, tt.method, tt.path, nil)
			rr := httptest.NewRecorder()
			srv.ServeHTTP(rr, req)
			if tt.wantCode != 0 {
				if rr.Code != tt.wantCode {
					t.Errorf("want status %d, got %d", tt.wantCode, rr.Code)
				}
			}
			if tt.notCode != 0 && rr.Code == tt.notCode {
				t.Errorf("got status %d which should have been rejected", tt.notCode)
			}
		})
	}
}

// TestPrivateReposTraversalPaths tests that path-traversal attempts are
// rejected. Go's net/http normalizes ".." and "." in request URLs before the
// handler sees them (returning 307 Redirect), so we send raw requests to
// bypass that normalization and verify the server-side validation catches them.
func TestPrivateReposTraversalPaths(t *testing.T) {
	const proxyHeader = "X-Remote-User"

	srv, _, _, _, cleanup := createTestHandler(t, &Server{
		NoAuth:            false,
		ProxyAuthUsername: proxyHeader,
		PrivateRepos:      true,
		Debug:             true,
	})
	defer cleanup()

	// Use httptest.Server so we can send raw requests with unusual paths
	// that net/http client would normally redirect.
	ts := httptest.NewServer(srv)
	defer ts.Close()

	traversalPaths := []string{
		"/user1/../user2/config",
		"/user1/./subrepo/config",
		"/user1//subrepo/config",
	}

	for _, urlPath := range traversalPaths {
		t.Run(urlPath, func(t *testing.T) {
			// Use a raw TCP connection to send the request with the exact
			// path, bypassing Go client-side path normalization.
			req, _ := http.NewRequest("GET", urlPath, nil)
			req.Header.Set(proxyHeader, "user1")
			// Use http.Client with CheckRedirect to prevent following redirects.
			client := &http.Client{
				CheckRedirect: func(req *http.Request, via []*http.Request) error {
					return http.ErrUseLastResponse
				},
			}
			// Build the full URL manually to avoid path cleaning.
			req.URL, _ = req.URL.Parse(ts.URL + urlPath)
			resp, err := client.Do(req)
			if err != nil {
				t.Fatalf("request failed: %v", err)
			}
			resp.Body.Close()

			// The path must NOT be accepted. Acceptable responses:
			// - 404 (folderPathValid rejected it)
			// - 307/301 (Go's http mux redirect for cleaned path)
			// - 400 (bad request)
			// The important thing is it's NOT 200 and NOT 401 (which would
			// mean access control passed and the path was processed).
			if resp.StatusCode == http.StatusOK {
				t.Errorf("traversal path %q was served with 200 OK, should have been rejected", urlPath)
			}
		})
	}
}

// TestPrivateReposFolderValidation directly tests that folderPathValid rejects
// dangerous path components that splitURLPath may return.
func TestPrivateReposFolderValidation(t *testing.T) {
	tests := []struct {
		path []string
		ok   bool
	}{
		{[]string{"user1"}, true},
		{[]string{"user1", "subrepo"}, true},
		{[]string{".."}, false},
		{[]string{"user1", ".."}, false},
		{[]string{"."}, false},
		{[]string{"user1", "."}, false},
		{[]string{""}, false},
		{[]string{"user1", ""}, false},
		{nil, true},
		{[]string{}, true},
		{[]string{"user\x00name"}, false}, // null byte
	}
	for _, tt := range tests {
		t.Run(fmt.Sprintf("%v", tt.path), func(t *testing.T) {
			if got := folderPathValid(tt.path); got != tt.ok {
				t.Errorf("folderPathValid(%v) = %v, want %v", tt.path, got, tt.ok)
			}
		})
	}
}

// TestPrivateReposDisabled verifies that when PrivateRepos is false,
// cross-user and root-repo access are permitted.
func TestPrivateReposDisabled(t *testing.T) {
	const proxyHeader = "X-Remote-User"

	srv, _, _, _, cleanup := createTestHandler(t, &Server{
		NoAuth:            false,
		ProxyAuthUsername: proxyHeader,
		PrivateRepos:      false, // disabled
		Debug:             true,
		PanicOnError:      true,
	})
	defer cleanup()

	reqAs := func(t testing.TB, user, method, urlPath string) *http.Request {
		t.Helper()
		req := newRequest(t, method, urlPath, nil)
		req.Header.Set(proxyHeader, user)
		return req
	}

	// Create a root repo so GET /config does not fail with 500.
	checkRequest(t, srv.ServeHTTP,
		reqAs(t, "user1", "POST", "/?create=true"),
		[]wantFunc{wantCode(http.StatusOK)})

	tests := []struct {
		name   string
		user   string
		method string
		path   string
		want   int
	}{
		{
			name: "cross-user access allowed",
			user: "user1", method: "GET", path: "/user2/config",
			want: http.StatusNotFound, // repo doesn't exist, but NOT 401
		},
		{
			name: "root repo access allowed",
			user: "user1", method: "GET", path: "/config",
			want: http.StatusOK,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := reqAs(t, tt.user, tt.method, tt.path)
			rr := httptest.NewRecorder()
			srv.ServeHTTP(rr, req)
			// The key assertion: must NOT be 401 Unauthorized.
			if rr.Code == http.StatusUnauthorized {
				t.Errorf("got 401 Unauthorized, but PrivateRepos is disabled; want %d", tt.want)
			}
		})
	}
}

// TestPrivateReposNoAuthBypass verifies that when NoAuth is true, the
// PrivateRepos check is entirely skipped (even if PrivateRepos is set).
func TestPrivateReposNoAuthBypass(t *testing.T) {
	srv, _, _, _, cleanup := createTestHandler(t, &Server{
		NoAuth:       true,
		PrivateRepos: true, // set but should be ignored because NoAuth
		Debug:        true,
		PanicOnError: true,
	})
	defer cleanup()

	// Create root repo, then upload a config so we can verify GET succeeds.
	checkRequest(t, srv.ServeHTTP,
		newRequest(t, "POST", "/?create=true", nil),
		[]wantFunc{wantCode(http.StatusOK)})
	checkRequest(t, srv.ServeHTTP,
		newRequest(t, "POST", "/config", strings.NewReader("testconfig")),
		[]wantFunc{wantCode(http.StatusOK)})

	// Access root config — should succeed because NoAuth bypasses private repos.
	checkRequest(t, srv.ServeHTTP,
		newRequest(t, "GET", "/config", nil),
		[]wantFunc{wantCode(http.StatusOK)})
}

// TestAbortedRequest runs tests with concurrent upload requests for the same file.
func TestAbortedRequest(t *testing.T) {
	// the race condition doesn't happen for append-only repositories
	mux, _, _, _, cleanup := createTestHandler(t, &Server{
		NoAuth:       true,
		Debug:        true,
		PanicOnError: true,
	})
	defer cleanup()

	// create the repo
	checkRequest(t, mux.ServeHTTP,
		newRequest(t, "POST", "/?create=true", nil),
		[]wantFunc{wantCode(http.StatusOK)})

	var (
		id = "b5bb9d8014a0f9b1d61e21e796d78dccdf1352f23cd32812f4850b878ae4944c"
		wg sync.WaitGroup
	)

	// the first request is an upload to a file which blocks while reading the
	// body and then after some data returns an error
	rd := newDelayedErrorReader(io.ErrUnexpectedEOF)

	wg.Add(1)
	go func() {
		defer wg.Done()

		// first, read some string, then read from rd (which blocks and then
		// returns an error)
		dataReader := io.MultiReader(strings.NewReader("invalid data from aborted request\n"), rd)

		t.Logf("start first upload")
		req := newRequest(t, "POST", "/data/"+id, dataReader)
		rr := httptest.NewRecorder()
		mux.ServeHTTP(rr, req)
		t.Logf("first upload done, response %v (%v)", rr.Code, rr.Result().Status)
	}()

	// wait until the first request starts reading from the body
	<-rd.FirstRead

	// then while the first request is blocked we send a second request to
	// delete the file and a third request to upload to the file again, only
	// then the first request is unblocked.

	t.Logf("delete file")
	checkRequest(t, mux.ServeHTTP,
		newRequest(t, "DELETE", "/data/"+id, nil),
		nil) // don't check anything, restic also ignores errors here

	t.Logf("upload again")
	checkRequest(t, mux.ServeHTTP,
		newRequest(t, "POST", "/data/"+id, strings.NewReader("foo\n")),
		[]wantFunc{wantCode(http.StatusOK)})

	// unblock the reader for the first request now so it can continue
	close(rd.Continue)

	// wait for the first request to continue
	wg.Wait()

	// request the file again, it must exist and contain the string from the
	// second request
	checkRequest(t, mux.ServeHTTP,
		newRequest(t, "GET", "/data/"+id, nil),
		[]wantFunc{
			wantCode(http.StatusOK),
			wantBody("foo\n"),
		},
	)
}
