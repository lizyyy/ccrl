// SPDX-License-Identifier: Apache-2.0

package proxy

import (
	"bytes"
	"io"
	"net/url"
	"strings"
	"testing"
)

func TestRequestGeneratePath(t *testing.T) {
	r := Request{
		Method: "GET",
		Params: map[string]string{
			"Supu": "42",
			"Tupu": "false",
			"Foo":  "bar",
		},
	}

	for i, testCase := range [][]string{
		{"/a/{{.Supu}}", "/a/42"},
		{"/a?b={{.Tupu}}", "/a?b=false"},
		{"/a/{{.Supu}}/foo/{{.Foo}}", "/a/42/foo/bar"},
		{"/a", "/a"},
	} {
		r.GeneratePath(testCase[0])
		if r.Path != testCase[1] {
			t.Errorf("%d: want %s, have %s", i, testCase[1], r.Path)
		}
	}
}

func TestRequest_Clone(t *testing.T) {
	r := Request{
		Method: "GET",
		Params: map[string]string{
			"Supu": "42",
			"Tupu": "false",
			"Foo":  "bar",
		},
		Headers: map[string][]string{
			"Content-Type": {"application/json"},
		},
	}
	clone := r.Clone()

	if len(r.Params) != len(clone.Params) {
		t.Errorf("wrong num of params. have: %d, want: %d", len(clone.Params), len(r.Params))
		return
	}
	for k, v := range r.Params {
		if res, ok := clone.Params[k]; !ok {
			t.Errorf("param %s not cloned", k)
		} else if res != v {
			t.Errorf("unexpected param %s. have: %s, want: %s", k, res, v)
		}
	}

	if len(r.Headers) != len(clone.Headers) {
		t.Errorf("wrong num of headers. have: %d, want: %d", len(clone.Headers), len(r.Headers))
		return
	}

	for k, vs := range r.Headers {
		if res, ok := clone.Headers[k]; !ok {
			t.Errorf("header %s not cloned", k)
		} else if len(res) != len(vs) {
			t.Errorf("unexpected header %s. have: %v, want: %v", k, res, vs)
		}
	}

	r.Headers["extra"] = []string{"supu"}

	if len(r.Headers) != len(clone.Headers) {
		t.Errorf("wrong num of headers. have: %d, want: %d", len(clone.Headers), len(r.Headers))
		return
	}

	for k, vs := range r.Headers {
		if res, ok := clone.Headers[k]; !ok {
			t.Errorf("header %s not cloned", k)
		} else if len(res) != len(vs) {
			t.Errorf("unexpected header %s. have: %v, want: %v", k, res, vs)
		}
	}
}

func TestCloneRequest(t *testing.T) {
	body := `{"a":1,"b":2}`
	r := Request{
		Method: "POST",
		Params: map[string]string{
			"Supu": "42",
			"Tupu": "false",
			"Foo":  "bar",
		},
		Headers: map[string][]string{
			"Content-Type": {"application/json"},
		},
		Body: io.NopCloser(strings.NewReader(body)),
	}
	clone := CloneRequest(&r)

	if len(r.Params) != len(clone.Params) {
		t.Errorf("wrong num of params. have: %d, want: %d", len(clone.Params), len(r.Params))
		return
	}
	for k, v := range r.Params {
		if res, ok := clone.Params[k]; !ok {
			t.Errorf("param %s not cloned", k)
		} else if res != v {
			t.Errorf("unexpected param %s. have: %s, want: %s", k, res, v)
		}
	}

	if len(r.Headers) != len(clone.Headers) {
		t.Errorf("wrong num of headers. have: %d, want: %d", len(clone.Headers), len(r.Headers))
		return
	}

	for k, vs := range r.Headers {
		if res, ok := clone.Headers[k]; !ok {
			t.Errorf("header %s not cloned", k)
		} else if len(res) != len(vs) {
			t.Errorf("unexpected header %s. have: %v, want: %v", k, res, vs)
		}
	}

	r.Headers["extra"] = []string{"supu"}

	if _, ok := clone.Headers["extra"]; ok {
		t.Error("the cloned instance shares its headers with the original one")
	}

	delete(r.Params, "Supu")

	if _, ok := clone.Params["Supu"]; !ok {
		t.Error("the cloned instance shares its params with the original one")
	}

	rb, _ := io.ReadAll(r.Body)
	cb, _ := io.ReadAll(clone.Body)

	if !bytes.Equal(cb, rb) || body != string(rb) {
		t.Errorf("unexpected bodies. original: %s, returned: %s", string(rb), string(cb))
	}
}

// TestCloneRequest_QueryNotShared proves that deep-cloning a request (as the
// merge middleware does for unsafe / sandboxed backends) gives every backend an
// independent copy of the query strings, including the underlying value slices.
// A downstream plugin that rewrites an allowed query value on one backend must
// not be visible to the other backends nor to the original request. This covers
// duplicate values under the same key, which is the case that used to bleed
// across backends because the []string was shared by reference.
func TestCloneRequest_QueryNotShared(t *testing.T) {
	original := Request{
		Method: "GET",
		Query: url.Values{
			"id":     {"1", "1"}, // duplicate values under the same key
			"filter": {"active"},
		},
		Params:  map[string]string{},
		Headers: map[string][]string{},
	}

	// two backends clone the same incoming request, like parallelMerge does
	// when reqClone == CloneRequest.
	backendA := CloneRequest(&original)
	backendB := CloneRequest(&original)

	// a downstream plugin on backend A rewrites an allowed query value
	// (slice-element write) and mutates the query map (Set/Add).
	backendA.Query["id"][0] = "A-modified"
	backendA.Query.Set("filter", "A-only")
	backendA.Query.Add("injected", "A")

	// backend B must still observe the original, untouched values.
	if got := backendB.Query["id"][0]; got != "1" {
		t.Errorf("backend B id[0] polluted by backend A: got %q, want %q", got, "1")
	}
	if got := backendB.Query["id"][1]; got != "1" {
		t.Errorf("backend B id[1] polluted by backend A: got %q, want %q", got, "1")
	}
	if got := backendB.Query.Get("filter"); got != "active" {
		t.Errorf("backend B filter polluted by backend A: got %q, want %q", got, "active")
	}
	if _, ok := backendB.Query["injected"]; ok {
		t.Error("backend B saw 'injected' key added by backend A")
	}

	// the original request held by the merge middleware must also be intact.
	if got := original.Query["id"][0]; got != "1" {
		t.Errorf("original id[0] polluted by backend A: got %q, want %q", got, "1")
	}
	if got := original.Query.Get("filter"); got != "active" {
		t.Errorf("original filter polluted by backend A: got %q, want %q", got, "active")
	}
	if _, ok := original.Query["injected"]; ok {
		t.Error("original saw 'injected' key added by backend A")
	}

	// sanity: backend A really did receive the modification, i.e. the clone is
	// a usable, independent request and not a frozen copy.
	if got := backendA.Query["id"][0]; got != "A-modified" {
		t.Errorf("backend A modification lost: got %q, want %q", got, "A-modified")
	}
}
