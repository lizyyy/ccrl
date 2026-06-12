package restful

import (
	"bytes"
	"compress/gzip"
	"compress/zlib"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// maxBodySizeTestHandler is a named route handler for body-size-limit tests.
// Using a named function avoids interfering with the global anonymousFuncCount
// used by TestAnonymousFuncNaming.
func maxBodySizeTestHandler(req *Request, resp *Response) {
	sam := new(Sample)
	err := req.ReadEntity(sam)
	if err != nil {
		svcErr, ok := err.(ServiceError)
		if ok {
			resp.WriteErrorString(svcErr.Code, svcErr.Message)
		} else {
			resp.WriteErrorString(500, err.Error())
		}
		return
	}
	resp.WriteAsJson(sam)
}

// TestReadEntityDefaultNoLimit verifies that without any configuration,
// ReadEntity reads the body without size restrictions (backward compatibility).
func TestReadEntityDefaultNoLimit(t *testing.T) {
	body := `{"Value":"` + strings.Repeat("x", 10000) + `"}`
	bodyReader := strings.NewReader(body)
	httpRequest, _ := http.NewRequest("POST", "/test", bodyReader)
	httpRequest.Header.Set("Content-Type", "application/json")
	request := NewRequest(httpRequest)

	sam := new(Sample)
	err := request.ReadEntity(sam)
	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}
	if len(sam.Value) != 10000 {
		t.Fatalf("expected value length 10000, got: %d", len(sam.Value))
	}
}

// TestReadEntityWithMaxBodySizeOK verifies that ReadEntity succeeds when the
// body is within the configured limit.
func TestReadEntityWithMaxBodySizeOK(t *testing.T) {
	body := `{"Value":"hello"}`
	bodyReader := strings.NewReader(body)
	httpRequest, _ := http.NewRequest("POST", "/test", bodyReader)
	httpRequest.Header.Set("Content-Type", "application/json")
	request := NewRequest(httpRequest)
	request.SetMaxBodySize(100) // 100 bytes, body is much smaller

	sam := new(Sample)
	err := request.ReadEntity(sam)
	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}
	if sam.Value != "hello" {
		t.Fatalf("expected 'hello', got: %q", sam.Value)
	}
}

// TestReadEntityWithMaxBodySizeExceeded verifies that ReadEntity returns a
// ServiceError with HTTP 413 when the body exceeds the configured limit.
func TestReadEntityWithMaxBodySizeExceeded(t *testing.T) {
	body := `{"Value":"` + strings.Repeat("x", 1000) + `"}`
	bodyReader := strings.NewReader(body)
	httpRequest, _ := http.NewRequest("POST", "/test", bodyReader)
	httpRequest.Header.Set("Content-Type", "application/json")
	request := NewRequest(httpRequest)
	request.SetMaxBodySize(50) // 50 bytes, body is much larger

	sam := new(Sample)
	err := request.ReadEntity(sam)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	svcErr, ok := err.(ServiceError)
	if !ok {
		t.Fatalf("expected ServiceError, got: %T: %v", err, err)
	}
	if svcErr.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected status %d, got: %d", http.StatusRequestEntityTooLarge, svcErr.Code)
	}
	if !strings.Contains(svcErr.Message, "too large") {
		t.Fatalf("expected error message to contain 'too large', got: %q", svcErr.Message)
	}
}

// TestContainerMaxBodySize verifies that the container-level max body size
// is enforced during request dispatch.
func TestContainerMaxBodySize(t *testing.T) {
	tearDown()
	container := NewContainer()
	container.SetMaxBodySize(50) // 50 bytes limit

	ws := new(WebService).Path("/test")
	ws.Route(ws.POST("").To(maxBodySizeTestHandler))
	container.Add(ws)

	// request body exceeds limit
	body := `{"Value":"` + strings.Repeat("x", 1000) + `"}`
	httpRequest, _ := http.NewRequest("POST", "/test", strings.NewReader(body))
	httpRequest.Header.Set("Content-Type", "application/json")
	httpWriter := httptest.NewRecorder()
	container.dispatch(httpWriter, httpRequest)

	if httpWriter.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected status %d, got: %d, body: %s", http.StatusRequestEntityTooLarge, httpWriter.Code, httpWriter.Body.String())
	}
}

// TestContainerMaxBodySizeOK verifies that requests within the container-level
// limit are processed normally.
func TestContainerMaxBodySizeOK(t *testing.T) {
	tearDown()
	container := NewContainer()
	container.SetMaxBodySize(1000)

	ws := new(WebService).Path("/test")
	ws.Route(ws.POST("").To(maxBodySizeTestHandler))
	container.Add(ws)

	body := `{"Value":"hello"}`
	httpRequest, _ := http.NewRequest("POST", "/test", strings.NewReader(body))
	httpRequest.Header.Set("Content-Type", "application/json")
	httpWriter := httptest.NewRecorder()
	container.dispatch(httpWriter, httpRequest)

	if httpWriter.Code != http.StatusOK {
		t.Fatalf("expected status %d, got: %d, body: %s", http.StatusOK, httpWriter.Code, httpWriter.Body.String())
	}
}

// TestRouteMaxBodySizeOverride verifies that a route-level MaxBodySize
// overrides the container-level setting.
func TestRouteMaxBodySizeOverride(t *testing.T) {
	tearDown()
	container := NewContainer()
	container.SetMaxBodySize(50) // container: 50 bytes

	ws := new(WebService).Path("/test")
	// route: override to 1000 bytes (more generous)
	ws.Route(ws.POST("").To(maxBodySizeTestHandler).MaxBodySize(1000))
	container.Add(ws)

	// body is 200 bytes — exceeds container limit (50) but within route limit (1000)
	body := `{"Value":"` + strings.Repeat("x", 200) + `"}`
	httpRequest, _ := http.NewRequest("POST", "/test", strings.NewReader(body))
	httpRequest.Header.Set("Content-Type", "application/json")
	httpWriter := httptest.NewRecorder()
	container.dispatch(httpWriter, httpRequest)

	if httpWriter.Code != http.StatusOK {
		t.Fatalf("expected status %d, got: %d, body: %s", http.StatusOK, httpWriter.Code, httpWriter.Body.String())
	}
}

// TestRouteMaxBodySizeOverrideToZero verifies that a route can disable the
// container-level limit by setting MaxBodySize to 0 (unlimited).
func TestRouteMaxBodySizeOverrideToZero(t *testing.T) {
	tearDown()
	container := NewContainer()
	container.SetMaxBodySize(50) // container: 50 bytes

	ws := new(WebService).Path("/test")
	// route: override to 0 (unlimited)
	ws.Route(ws.POST("").To(maxBodySizeTestHandler).MaxBodySize(0))
	container.Add(ws)

	// body is huge — should succeed because route overrides to unlimited
	body := `{"Value":"` + strings.Repeat("x", 10000) + `"}`
	httpRequest, _ := http.NewRequest("POST", "/test", strings.NewReader(body))
	httpRequest.Header.Set("Content-Type", "application/json")
	httpWriter := httptest.NewRecorder()
	container.dispatch(httpWriter, httpRequest)

	if httpWriter.Code != http.StatusOK {
		t.Fatalf("expected status %d, got: %d, body: %s", http.StatusOK, httpWriter.Code, httpWriter.Body.String())
	}
}

// TestRouteMaxBodySizeTighterThanContainer verifies that a route can set a
// tighter limit than the container.
func TestRouteMaxBodySizeTighterThanContainer(t *testing.T) {
	tearDown()
	container := NewContainer()
	container.SetMaxBodySize(10000) // container: 10KB

	ws := new(WebService).Path("/test")
	// route: override to 30 bytes (very tight)
	ws.Route(ws.POST("").To(maxBodySizeTestHandler).MaxBodySize(30))
	container.Add(ws)

	body := `{"Value":"this body is definitely too long for the route limit"}`
	httpRequest, _ := http.NewRequest("POST", "/test", strings.NewReader(body))
	httpRequest.Header.Set("Content-Type", "application/json")
	httpWriter := httptest.NewRecorder()
	container.dispatch(httpWriter, httpRequest)

	if httpWriter.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected status %d, got: %d, body: %s", http.StatusRequestEntityTooLarge, httpWriter.Code, httpWriter.Body.String())
	}
}

// TestMaxBodySizeWithGzipCompressedBody verifies that the body size limit
// applies to the DECOMPRESSED body, protecting against zip bombs.
func TestMaxBodySizeWithGzipCompressedBody(t *testing.T) {
	// Create a small gzip payload that decompresses to a large body
	largeBody := `{"Value":"` + strings.Repeat("x", 5000) + `"}`
	var compressed bytes.Buffer
	gw := gzip.NewWriter(&compressed)
	_, err := io.WriteString(gw, largeBody)
	if err != nil {
		t.Fatal(err)
	}
	gw.Close()

	// Compressed size is much smaller than decompressed size
	if compressed.Len() >= len(largeBody) {
		t.Skip("compression did not reduce size, skipping")
	}

	httpRequest, _ := http.NewRequest("POST", "/", bytes.NewReader(compressed.Bytes()))
	httpRequest.Header.Set("Content-Type", "application/json")
	httpRequest.Header.Set("Content-Encoding", "gzip")

	// Set limit to 100 bytes — decompressed body is ~5000+ bytes, should fail
	request := NewRequest(httpRequest)
	request.SetMaxBodySize(100)

	sam := new(Sample)
	err = request.ReadEntity(sam)
	if err == nil {
		t.Fatal("expected error for decompressed body exceeding limit, got nil")
	}
	svcErr, ok := err.(ServiceError)
	if !ok {
		t.Fatalf("expected ServiceError, got: %T: %v", err, err)
	}
	if svcErr.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected status %d, got: %d", http.StatusRequestEntityTooLarge, svcErr.Code)
	}
}

// TestMaxBodySizeWithGzipCompressedBodyOK verifies that a gzip-compressed body
// within the decompressed limit succeeds.
func TestMaxBodySizeWithGzipCompressedBodyOK(t *testing.T) {
	smallBody := `{"Value":"hi"}`
	var compressed bytes.Buffer
	gw := gzip.NewWriter(&compressed)
	_, err := io.WriteString(gw, smallBody)
	if err != nil {
		t.Fatal(err)
	}
	gw.Close()

	httpRequest, _ := http.NewRequest("POST", "/", bytes.NewReader(compressed.Bytes()))
	httpRequest.Header.Set("Content-Type", "application/json")
	httpRequest.Header.Set("Content-Encoding", "gzip")

	request := NewRequest(httpRequest)
	request.SetMaxBodySize(1000) // plenty of room for decompressed body

	sam := new(Sample)
	err = request.ReadEntity(sam)
	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}
	if sam.Value != "hi" {
		t.Fatalf("expected 'hi', got: %q", sam.Value)
	}
}

// TestMaxBodySizeWithDeflateCompressedBody verifies that the body size limit
// applies to the DECOMPRESSED body for deflate-compressed requests.
func TestMaxBodySizeWithDeflateCompressedBody(t *testing.T) {
	largeBody := `{"Value":"` + strings.Repeat("x", 5000) + `"}`
	var compressed bytes.Buffer
	zw := zlib.NewWriter(&compressed)
	_, err := io.WriteString(zw, largeBody)
	if err != nil {
		t.Fatal(err)
	}
	zw.Close()

	httpRequest, _ := http.NewRequest("POST", "/", bytes.NewReader(compressed.Bytes()))
	httpRequest.Header.Set("Content-Type", "application/json")
	httpRequest.Header.Set("Content-Encoding", "deflate")

	// Limit is smaller than decompressed body
	request := NewRequest(httpRequest)
	request.SetMaxBodySize(100)

	sam := new(Sample)
	err = request.ReadEntity(sam)
	if err == nil {
		t.Fatal("expected error for decompressed body exceeding limit, got nil")
	}
	svcErr, ok := err.(ServiceError)
	if !ok {
		t.Fatalf("expected ServiceError, got: %T: %v", err, err)
	}
	if svcErr.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected status %d, got: %d", http.StatusRequestEntityTooLarge, svcErr.Code)
	}
}

// TestContainerNoMaxBodySizeSet verifies that the default (no limit) behavior
// works at the container level too.
func TestContainerNoMaxBodySizeSet(t *testing.T) {
	tearDown()
	container := NewContainer()
	// No SetMaxBodySize call — should be unlimited

	ws := new(WebService).Path("/test")
	ws.Route(ws.POST("").To(maxBodySizeTestHandler))
	container.Add(ws)

	body := `{"Value":"` + strings.Repeat("x", 50000) + `"}`
	httpRequest, _ := http.NewRequest("POST", "/test", strings.NewReader(body))
	httpRequest.Header.Set("Content-Type", "application/json")
	httpWriter := httptest.NewRecorder()
	container.dispatch(httpWriter, httpRequest)

	if httpWriter.Code != http.StatusOK {
		t.Fatalf("expected status %d, got: %d, body: %s", http.StatusOK, httpWriter.Code, httpWriter.Body.String())
	}
}

// TestMaxBodySizeExactBoundary verifies behavior at the exact boundary.
func TestMaxBodySizeExactBoundary(t *testing.T) {
	body := `{"Value":"hello"}`
	bodyLen := int64(len(body)) // 17 bytes

	// Exactly at the limit — should succeed
	t.Run("exact limit", func(t *testing.T) {
		httpRequest, _ := http.NewRequest("POST", "/test", strings.NewReader(body))
		httpRequest.Header.Set("Content-Type", "application/json")
		request := NewRequest(httpRequest)
		request.SetMaxBodySize(bodyLen)

		sam := new(Sample)
		err := request.ReadEntity(sam)
		if err != nil {
			t.Fatalf("expected no error at exact limit, got: %v", err)
		}
		if sam.Value != "hello" {
			t.Fatalf("expected 'hello', got: %q", sam.Value)
		}
	})

	// One byte below the limit — should fail
	t.Run("one byte over", func(t *testing.T) {
		httpRequest, _ := http.NewRequest("POST", "/test", strings.NewReader(body))
		httpRequest.Header.Set("Content-Type", "application/json")
		request := NewRequest(httpRequest)
		request.SetMaxBodySize(bodyLen - 1)

		sam := new(Sample)
		err := request.ReadEntity(sam)
		if err == nil {
			t.Fatal("expected error when exceeding limit by 1 byte, got nil")
		}
	})
}
