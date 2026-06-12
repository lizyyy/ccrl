package restful

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"io/ioutil"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
)

func TestQueryParameter(t *testing.T) {
	hreq := http.Request{Method: "GET"}
	hreq.URL, _ = url.Parse("http://www.google.com/search?q=foo&q=bar")
	rreq := Request{Request: &hreq}
	if rreq.QueryParameter("q") != "foo" {
		t.Errorf("q!=foo %#v", rreq)
	}
}

func TestQueryParameters(t *testing.T) {
	hreq := http.Request{Method: "GET"}
	hreq.URL, _ = url.Parse("http://www.google.com/search?q=foo&q=bar")
	rreq := Request{Request: &hreq}
	parameters := rreq.QueryParameters("q")
	if len(parameters) != 2 {
		t.Fatalf("len(q)!=2 %#v", rreq)
	} else {
		if parameters[0] != "foo" || parameters[1] != "bar" {
			t.Fatalf("invalid content: required [\"foo\" \"bar\", got: %#v", parameters)
		}
	}
}

type Anything map[string]interface{}

type Number struct {
	ValueFloat float64
	ValueInt   int64
}

type Sample struct {
	Value string
}

func TestReadEntityJson(t *testing.T) {
	bodyReader := strings.NewReader(`{"Value" : "42"}`)
	httpRequest, _ := http.NewRequest("GET", "/test", bodyReader)
	httpRequest.Header.Set("Content-Type", "application/json")
	request := &Request{Request: httpRequest}
	sam := new(Sample)
	request.ReadEntity(sam)
	if sam.Value != "42" {
		t.Fatal("read failed")
	}
}

func TestReadEntityJsonCharset(t *testing.T) {
	bodyReader := strings.NewReader(`{"Value" : "42"}`)
	httpRequest, _ := http.NewRequest("GET", "/test", bodyReader)
	httpRequest.Header.Set("Content-Type", "application/json; charset=UTF-8")
	request := NewRequest(httpRequest)
	sam := new(Sample)
	request.ReadEntity(sam)
	if sam.Value != "42" {
		t.Fatal("read failed")
	}
}

func TestReadEntityJsonNumber(t *testing.T) {
	bodyReader := strings.NewReader(`{"Value" : 4899710515899924123}`)
	httpRequest, _ := http.NewRequest("GET", "/test", bodyReader)
	httpRequest.Header.Set("Content-Type", "application/json")
	request := &Request{Request: httpRequest}
	any := make(Anything)
	request.ReadEntity(&any)
	number, ok := any["Value"].(json.Number)
	if !ok {
		t.Fatal("read failed")
	}
	vint, err := number.Int64()
	if err != nil {
		t.Fatal("convert failed")
	}
	if vint != 4899710515899924123 {
		t.Fatal("read failed")
	}
	vfloat, err := number.Float64()
	if err != nil {
		t.Fatal("convert failed")
	}
	// match the default behaviour
	vstring := strconv.FormatFloat(vfloat, 'e', 15, 64)
	if vstring != "4.899710515899924e+18" {
		t.Fatal("convert float64 failed")
	}
}

func TestReadEntityJsonLong(t *testing.T) {
	bodyReader := strings.NewReader(`{"ValueFloat" : 4899710515899924123, "ValueInt": 4899710515899924123}`)
	httpRequest, _ := http.NewRequest("GET", "/test", bodyReader)
	httpRequest.Header.Set("Content-Type", "application/json")
	request := &Request{Request: httpRequest}
	number := new(Number)
	request.ReadEntity(&number)
	if number.ValueInt != 4899710515899924123 {
		t.Fatal("read failed")
	}
	// match the default behaviour
	vstring := strconv.FormatFloat(number.ValueFloat, 'e', 15, 64)
	if vstring != "4.899710515899924e+18" {
		t.Fatal("convert float64 failed")
	}
}

func TestBodyParameter(t *testing.T) {
	bodyReader := strings.NewReader(`value1=42&value2=43`)
	httpRequest, _ := http.NewRequest("POST", "/test?value1=44", bodyReader) // POST and PUT body parameters take precedence over URL query string
	httpRequest.Header.Set("Content-Type", "application/x-www-form-urlencoded; charset=UTF-8")
	request := NewRequest(httpRequest)
	v1, err := request.BodyParameter("value1")
	if err != nil {
		t.Error(err)
	}
	v2, err := request.BodyParameter("value2")
	if err != nil {
		t.Error(err)
	}
	if v1 != "42" || v2 != "43" {
		t.Fatal("read failed")
	}
}

func TestReadEntityUnkown(t *testing.T) {
	bodyReader := strings.NewReader("?")
	httpRequest, _ := http.NewRequest("GET", "/test", bodyReader)
	httpRequest.Header.Set("Content-Type", "application/rubbish")
	request := NewRequest(httpRequest)
	sam := new(Sample)
	err := request.ReadEntity(sam)
	if err == nil {
		t.Fatal("read should be in error")
	}
}

func TestSetAttribute(t *testing.T) {
	bodyReader := strings.NewReader("?")
	httpRequest, _ := http.NewRequest("GET", "/test", bodyReader)
	request := NewRequest(httpRequest)
	request.SetAttribute("go", "there")
	there := request.Attribute("go")
	if there != "there" {
		t.Fatalf("missing request attribute:%v", there)
	}
}

func TestReadEntityWithinBodyLimit(t *testing.T) {
	DefaultRequestBodyLimit(1024)
	defer DefaultRequestBodyLimit(0)

	bodyReader := strings.NewReader(`{"Value":"42"}`)
	httpRequest, _ := http.NewRequest("POST", "/test", bodyReader)
	httpRequest.Header.Set("Content-Type", "application/json")
	request := NewRequest(httpRequest)
	sam := new(Sample)
	if err := request.ReadEntity(sam); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if sam.Value != "42" {
		t.Fatalf("read failed, got %q", sam.Value)
	}
}

func TestReadEntityExceedsBodyLimit(t *testing.T) {
	DefaultRequestBodyLimit(16)
	defer DefaultRequestBodyLimit(0)

	// a single JSON value larger than the configured limit forces the decoder to
	// read past the limit
	big := strings.Repeat("a", 256)
	bodyReader := strings.NewReader(`{"Value":"` + big + `"}`)
	httpRequest, _ := http.NewRequest("POST", "/test", bodyReader)
	httpRequest.Header.Set("Content-Type", "application/json")
	request := NewRequest(httpRequest)
	sam := new(Sample)
	err := request.ReadEntity(sam)
	if err == nil {
		t.Fatal("expected an error because the body exceeds the limit")
	}
	serr, ok := err.(ServiceError)
	if !ok {
		t.Fatalf("expected a ServiceError, got %T: %v", err, err)
	}
	if serr.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected status %d, got %d", http.StatusRequestEntityTooLarge, serr.Code)
	}
}

func TestReadEntityDefaultBodyLimitIsUnlimited(t *testing.T) {
	// with no limit configured (the default) behavior is unchanged: a large body
	// is read in full
	big := strings.Repeat("a", 1<<20) // 1 MiB
	bodyReader := strings.NewReader(`{"Value":"` + big + `"}`)
	httpRequest, _ := http.NewRequest("POST", "/test", bodyReader)
	httpRequest.Header.Set("Content-Type", "application/json")
	request := NewRequest(httpRequest)
	sam := new(Sample)
	if err := request.ReadEntity(sam); err != nil {
		t.Fatalf("unexpected error with default (unlimited) config: %v", err)
	}
	if len(sam.Value) != 1<<20 {
		t.Fatalf("read failed, got %d bytes", len(sam.Value))
	}
}

func TestReadEntityGzipExceedsDecompressedBodyLimit(t *testing.T) {
	// the limit must apply to the decompressed payload so that a small compressed
	// body cannot expand past it (zip bomb protection)
	const limit = 128
	DefaultRequestBodyLimit(limit)
	defer DefaultRequestBodyLimit(0)

	big := strings.Repeat("a", 8192) // compresses tiny, expands well past the limit
	payload := `{"Value":"` + big + `"}`

	b := new(bytes.Buffer)
	w := newGzipWriter()
	w.Reset(b)
	io.WriteString(w, payload)
	w.Flush()
	w.Close()

	if b.Len() >= limit {
		t.Fatalf("precondition failed: compressed size %d should be below the limit %d to prove the limit applies to decompressed bytes", b.Len(), limit)
	}

	httpRequest, _ := http.NewRequest("POST", "/", bytes.NewReader(b.Bytes()))
	httpRequest.Header.Set("Content-Type", "application/json")
	httpRequest.Header.Set("Content-Encoding", "gzip")
	request := NewRequest(httpRequest)

	sam := new(Sample)
	err := request.ReadEntity(sam)
	if err == nil {
		t.Fatal("expected an error because the decompressed body exceeds the limit")
	}
	serr, ok := err.(ServiceError)
	if !ok {
		t.Fatalf("expected a ServiceError, got %T: %v", err, err)
	}
	if serr.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected status %d, got %d", http.StatusRequestEntityTooLarge, serr.Code)
	}
}

func TestReadEntityGzipWithinBodyLimit(t *testing.T) {
	DefaultRequestBodyLimit(1024)
	defer DefaultRequestBodyLimit(0)

	b := new(bytes.Buffer)
	w := newGzipWriter()
	w.Reset(b)
	io.WriteString(w, `{"Value":"hi"}`)
	w.Flush()
	w.Close()

	httpRequest, _ := http.NewRequest("POST", "/", bytes.NewReader(b.Bytes()))
	httpRequest.Header.Set("Content-Type", "application/json")
	httpRequest.Header.Set("Content-Encoding", "gzip")
	request := NewRequest(httpRequest)

	sam := new(Sample)
	if err := request.ReadEntity(sam); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if sam.Value != "hi" {
		t.Fatalf("read failed, got %q", sam.Value)
	}
}

func TestLimitedReadCloser(t *testing.T) {
	// reading exactly the limit succeeds
	r := newLimitedReadCloser(ioutil.NopCloser(strings.NewReader("12345")), 5)
	data, err := ioutil.ReadAll(r)
	if err != nil {
		t.Fatalf("unexpected error reading exactly the limit: %v", err)
	}
	if string(data) != "12345" {
		t.Fatalf("got %q want 12345", string(data))
	}

	// reading one byte past the limit returns errRequestEntityTooLarge
	r = newLimitedReadCloser(ioutil.NopCloser(strings.NewReader("123456")), 5)
	if _, err := ioutil.ReadAll(r); !errors.Is(err, errRequestEntityTooLarge) {
		t.Fatalf("expected errRequestEntityTooLarge, got %v", err)
	}
}
