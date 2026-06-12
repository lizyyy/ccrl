package restful

// Copyright 2013 Ernest Micklei. All rights reserved.
// Use of this source code is governed by a license
// that can be found in the LICENSE file.

import (
	"compress/zlib"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sync/atomic"
)

var defaultRequestContentType string

// defaultRequestBodyLimit is the maximum number of bytes ReadEntity reads from a
// request body (after optional decompression). A value <= 0 means unlimited,
// which is the default so existing behavior is unchanged. Configure it with
// DefaultRequestBodyLimit. It is accessed atomically so it may be set during
// startup while requests are served.
var defaultRequestBodyLimit int64

// errRequestEntityTooLarge is produced by the limiting body reader when a request
// body exceeds the configured limit. ReadEntity converts it into a ServiceError
// with status http.StatusRequestEntityTooLarge (413).
var errRequestEntityTooLarge = errors.New("restful: request entity too large")

// Request is a wrapper for a http Request that provides convenience methods
type Request struct {
	Request        *http.Request
	pathParameters map[string]string
	attributes     map[string]interface{} // for storing request-scoped values
	selectedRoute  *Route                 // is nil when no route was matched
}

func NewRequest(httpRequest *http.Request) *Request {
	return &Request{
		Request:        httpRequest,
		pathParameters: map[string]string{},
		attributes:     map[string]interface{}{},
	} // empty parameters, attributes
}

// If ContentType is missing or */* is given then fall back to this type, otherwise
// a "Unable to unmarshal content of type:" response is returned.
// Valid values are restful.MIME_JSON and restful.MIME_XML
// Example:
//
//	restful.DefaultRequestContentType(restful.MIME_JSON)
func DefaultRequestContentType(mime string) {
	defaultRequestContentType = mime
}

// DefaultRequestBodyLimit sets the maximum number of bytes that ReadEntity reads
// from a request body. The limit applies to the decoded payload, i.e. after any
// Content-Encoding (gzip/deflate) decompression, which guards against compressed
// "zip bomb" payloads that are small on the wire but expand to a very large size.
//
// When a body exceeds the limit, ReadEntity returns a ServiceError with status
// 413 (Request Entity Too Large). A value <= 0 disables the limit; the default is
// 0 so behavior is unchanged unless configured. Set it once during startup, e.g.:
//
//	restful.DefaultRequestBodyLimit(10 << 20) // 10 MiB
func DefaultRequestBodyLimit(maxBytes int64) {
	atomic.StoreInt64(&defaultRequestBodyLimit, maxBytes)
}

// PathParameter accesses the Path parameter value by its name
func (r *Request) PathParameter(name string) string {
	return r.pathParameters[name]
}

// PathParameters accesses the Path parameter values
func (r *Request) PathParameters() map[string]string {
	return r.pathParameters
}

// QueryParameter returns the (first) Query parameter value by its name
func (r *Request) QueryParameter(name string) string {
	return r.Request.URL.Query().Get(name)
}

// QueryParameters returns the all the query parameters values by name
func (r *Request) QueryParameters(name string) []string {
	return r.Request.URL.Query()[name]
}

// BodyParameter parses the body of the request (once for typically a POST or a PUT) and returns the value of the given name or an error.
func (r *Request) BodyParameter(name string) (string, error) {
	err := r.Request.ParseForm()
	if err != nil {
		return "", err
	}
	return r.Request.PostFormValue(name), nil
}

// HeaderParameter returns the HTTP Header value of a Header name or empty if missing
func (r *Request) HeaderParameter(name string) string {
	return r.Request.Header.Get(name)
}

// ReadEntity checks the Accept header and reads the content into the entityPointer.
func (r *Request) ReadEntity(entityPointer interface{}) (err error) {
	contentType := r.Request.Header.Get(HEADER_ContentType)
	contentEncoding := r.Request.Header.Get(HEADER_ContentEncoding)

	// check if the request body needs decompression
	if ENCODING_GZIP == contentEncoding {
		gzipReader := currentCompressorProvider.AcquireGzipReader()
		defer currentCompressorProvider.ReleaseGzipReader(gzipReader)
		gzipReader.Reset(r.Request.Body)
		r.Request.Body = gzipReader
	} else if ENCODING_DEFLATE == contentEncoding {
		zlibReader, err := zlib.NewReader(r.Request.Body)
		if err != nil {
			return err
		}
		r.Request.Body = zlibReader
	}

	// optionally limit how much is read from the (possibly decompressed) body
	limit := atomic.LoadInt64(&defaultRequestBodyLimit)
	if limit > 0 {
		r.Request.Body = newLimitedReadCloser(r.Request.Body, limit)
	}

	// lookup the EntityReader, use defaultRequestContentType if needed and provided
	entityReader, ok := entityAccessRegistry.accessorAt(contentType)
	if !ok {
		if len(defaultRequestContentType) != 0 {
			entityReader, ok = entityAccessRegistry.accessorAt(defaultRequestContentType)
		}
		if !ok {
			return NewError(http.StatusBadRequest, "Unable to unmarshal content of type:"+contentType)
		}
	}
	err = entityReader.Read(r, entityPointer)
	if err != nil && errors.Is(err, errRequestEntityTooLarge) {
		return NewError(
			http.StatusRequestEntityTooLarge,
			fmt.Sprintf("request entity is too large; the limit is %d bytes", limit),
		)
	}
	return err
}

// limitedReadCloser wraps an io.ReadCloser and returns errRequestEntityTooLarge
// once an attempt is made to read more than max bytes. Reading exactly max bytes
// is allowed. It implements io.ReadCloser and delegates Close to the source.
type limitedReadCloser struct {
	source    io.ReadCloser
	remaining int64
	err       error
}

// newLimitedReadCloser returns a limitedReadCloser allowing at most max bytes to
// be read from source. It should only be used when max > 0.
func newLimitedReadCloser(source io.ReadCloser, max int64) *limitedReadCloser {
	return &limitedReadCloser{source: source, remaining: max}
}

func (l *limitedReadCloser) Read(p []byte) (int, error) {
	if l.err != nil {
		return 0, l.err
	}
	if len(p) == 0 {
		return 0, nil
	}
	// Read at most one byte beyond the remaining budget so the limit can be
	// detected without buffering the whole oversized body.
	if int64(len(p)) > l.remaining+1 {
		p = p[:l.remaining+1]
	}
	n, err := l.source.Read(p)
	if int64(n) <= l.remaining {
		l.remaining -= int64(n)
		l.err = err
		return n, err
	}
	// The source produced more than the remaining budget: the body is too large.
	n = int(l.remaining)
	l.remaining = 0
	l.err = errRequestEntityTooLarge
	return n, l.err
}

func (l *limitedReadCloser) Close() error {
	return l.source.Close()
}

// SetAttribute adds or replaces the attribute with the given value.
func (r *Request) SetAttribute(name string, value interface{}) {
	r.attributes[name] = value
}

// Attribute returns the value associated to the given name. Returns nil if absent.
func (r Request) Attribute(name string) interface{} {
	return r.attributes[name]
}

// SelectedRoutePath root path + route path that matched the request, e.g. /meetings/{id}/attendees
// If no route was matched then return an empty string.
func (r Request) SelectedRoutePath() string {
	if r.selectedRoute == nil {
		return ""
	}
	// skip creating an accessor
	return r.selectedRoute.Path
}

// SelectedRoute returns a reader to access the selected Route by the container
// Returns nil if no route was matched.
func (r Request) SelectedRoute() RouteReader {
	if r.selectedRoute == nil {
		return nil
	}
	return routeAccessor{route: r.selectedRoute}
}
