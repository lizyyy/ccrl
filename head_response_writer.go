package restful

// Copyright 2024 Ernest Micklei. All rights reserved.
// Use of this source code is governed by a license
// that can be found in the LICENSE file.

import "net/http"

// headResponseWriter wraps an http.ResponseWriter to suppress body writes
// for HEAD requests that are served via a GET route fallback.
// It preserves status code and response headers, conforming to HTTP HEAD
// semantics (RFC 7231 §4.3.2): the server MUST NOT send a message body
// in a response to a HEAD request.
type headResponseWriter struct {
	http.ResponseWriter
}

// Write discards the body data but reports success so that the handler
// does not treat the write as failed. This ensures correct Content-Length
// behavior in handlers that check the returned byte count.
func (w *headResponseWriter) Write(b []byte) (int, error) {
	return len(b), nil
}
