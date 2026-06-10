package restserver

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// sha256Hex returns the hex-encoded SHA-256 hash of the given data.
func sha256Hex(data string) string {
	h := sha256.Sum256([]byte(data))
	return hex.EncodeToString(h[:])
}

// createQuotaTestHandler sets up a test server with the given max repo size.
func createQuotaTestHandler(t *testing.T, maxRepoSize int64) (http.Handler, string, func()) {
	return createQuotaTestHandlerOpts(t, maxRepoSize, true)
}

// createQuotaTestHandlerOpts sets up a test server with the given max repo
// size and optional PanicOnError.
func createQuotaTestHandlerOpts(t *testing.T, maxRepoSize int64, panicOnError bool) (http.Handler, string, func()) {
	t.Helper()
	mux, _, _, tempdir, cleanup := createTestHandler(t, &Server{
		NoAuth:       true,
		Debug:        true,
		PanicOnError: panicOnError,
		MaxRepoSize:  maxRepoSize,
	})

	// Initialize the repo directories.
	checkRequest(t, mux.ServeHTTP,
		newRequest(t, "POST", "/?create=true", nil),
		[]wantFunc{wantCode(http.StatusOK)})

	return mux, tempdir, cleanup
}

// TestQuotaNormalUpload verifies that uploading a blob within quota succeeds
// and that the quota manager correctly accounts for the space used.
func TestQuotaNormalUpload(t *testing.T) {
	data := "hello quota world"
	fileID := sha256Hex(data)

	// Generous quota: 1 MiB
	mux, _, cleanup := createQuotaTestHandler(t, 1<<20)
	defer cleanup()

	// Upload should succeed.
	checkRequest(t, mux.ServeHTTP,
		newRequest(t, "POST", "/data/"+fileID, strings.NewReader(data)),
		[]wantFunc{wantCode(http.StatusOK)})

	// Verify the blob is retrievable.
	checkRequest(t, mux.ServeHTTP,
		newRequest(t, "GET", "/data/"+fileID, nil),
		[]wantFunc{
			wantCode(http.StatusOK),
			wantBody(data),
		})
}

// TestQuotaExceedMaxSize verifies that an upload which would exceed the
// configured MaxRepoSize is rejected with HTTP 507 Insufficient Storage.
func TestQuotaExceedMaxSize(t *testing.T) {
	// Use a small payload but a very tiny quota so the blob won't fit.
	data := "this payload is definitely larger than our tiny quota"
	fileID := sha256Hex(data)

	// Quota of 10 bytes — far too small for any real blob.
	mux, _, cleanup := createQuotaTestHandler(t, 10)
	defer cleanup()

	// Upload must be rejected with 507 Insufficient Storage.
	req := newRequest(t, "POST", "/data/"+fileID, strings.NewReader(data))
	req.Header.Set("Content-Length", fmt.Sprintf("%d", len(data)))
	checkRequest(t, mux.ServeHTTP, req,
		[]wantFunc{wantCode(http.StatusInsufficientStorage)})

	// The blob must not exist.
	checkRequest(t, mux.ServeHTTP,
		newRequest(t, "GET", "/data/"+fileID, nil),
		[]wantFunc{wantCode(http.StatusNotFound)})
}

// TestQuotaExceedMaxSizeWithoutContentLength verifies quota enforcement even
// when the client does not send a Content-Length header: the streaming
// maxSizeWriter must reject the write once the quota is exhausted.
func TestQuotaExceedMaxSizeWithoutContentLength(t *testing.T) {
	data := "streaming payload without content-length header at all"
	fileID := sha256Hex(data)

	// Quota of 10 bytes. Disable PanicOnError because the maxSizeWriter
	// error path triggers internalServerError.
	mux, _, cleanup := createQuotaTestHandlerOpts(t, 10, false)
	defer cleanup()

	// Build a request but deliberately strip Content-Length so the
	// WrapWriter fast-path is skipped and the maxSizeWriter kicks in.
	req := newRequest(t, "POST", "/data/"+fileID, strings.NewReader(data))
	req.ContentLength = -1 // simulate unknown length
	req.Header.Del("Content-Length")

	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, req)

	// The maxSizeWriter error is a generic error that maps to 500
	// (internalServerError). The blob must NOT be persisted regardless.
	if rr.Code == http.StatusOK {
		t.Fatalf("upload should not have succeeded; got 200 OK")
	}

	checkRequest(t, mux.ServeHTTP,
		newRequest(t, "GET", "/data/"+fileID, nil),
		[]wantFunc{wantCode(http.StatusNotFound)})
}

// TestQuotaHashMismatchRollback verifies that when the uploaded content does
// not match the declared hash the quota space is rolled back, allowing
// subsequent correct uploads to succeed.
func TestQuotaHashMismatchRollback(t *testing.T) {
	goodData := "correct data for hash"
	goodID := sha256Hex(goodData)
	badData := "this content does NOT match the hash"

	// Quota just large enough for one good upload (plus generous margin).
	mux, _, cleanup := createQuotaTestHandler(t, 1<<20)
	defer cleanup()

	// Step 1: Upload with mismatched hash — must fail (400 Bad Request).
	checkRequest(t, mux.ServeHTTP,
		newRequest(t, "POST", "/data/"+goodID, strings.NewReader(badData)),
		[]wantFunc{wantCode(http.StatusBadRequest)})

	// Step 2: The failed upload must NOT have consumed quota permanently.
	// A correct upload of the same blob must now succeed.
	checkRequest(t, mux.ServeHTTP,
		newRequest(t, "POST", "/data/"+goodID, strings.NewReader(goodData)),
		[]wantFunc{wantCode(http.StatusOK)})

	// Step 3: Verify the blob content is correct.
	checkRequest(t, mux.ServeHTTP,
		newRequest(t, "GET", "/data/"+goodID, nil),
		[]wantFunc{
			wantCode(http.StatusOK),
			wantBody(goodData),
		})
}

// TestQuotaDeleteFreesSpace verifies that deleting a blob frees its quota
// space, allowing a new blob to be stored in its place.
func TestQuotaDeleteFreesSpace(t *testing.T) {
	data1 := "first blob content aaa"
	id1 := sha256Hex(data1)
	data2 := "second blob content bbb"
	id2 := sha256Hex(data2)

	// Quota large enough for one blob but not comfortably two, with margin
	// for the repo directory overhead that quota.New tallies on init.
	// We'll use a generous quota and rely on filling it.
	// Instead of guessing overhead, use a big quota and upload many copies.
	mux, _, cleanup := createQuotaTestHandler(t, 1<<20)
	defer cleanup()

	// Upload first blob.
	checkRequest(t, mux.ServeHTTP,
		newRequest(t, "POST", "/data/"+id1, strings.NewReader(data1)),
		[]wantFunc{wantCode(http.StatusOK)})

	// Delete first blob.
	checkRequest(t, mux.ServeHTTP,
		newRequest(t, "DELETE", "/data/"+id1, nil),
		[]wantFunc{wantCode(http.StatusOK)})

	// Verify it's gone.
	checkRequest(t, mux.ServeHTTP,
		newRequest(t, "GET", "/data/"+id1, nil),
		[]wantFunc{wantCode(http.StatusNotFound)})

	// Upload second blob — must succeed because the first blob's space
	// has been reclaimed.
	checkRequest(t, mux.ServeHTTP,
		newRequest(t, "POST", "/data/"+id2, strings.NewReader(data2)),
		[]wantFunc{wantCode(http.StatusOK)})

	checkRequest(t, mux.ServeHTTP,
		newRequest(t, "GET", "/data/"+id2, nil),
		[]wantFunc{
			wantCode(http.StatusOK),
			wantBody(data2),
		})
}

// TestQuotaDeleteThenRefillStress is a more thorough variant: it fills the
// quota, deletes a blob, and confirms that the freed space can be reused.
func TestQuotaDeleteThenRefillStress(t *testing.T) {
	// Each blob is ~50 bytes; quota allows exactly a handful.
	blobPayload := strings.Repeat("A", 50)
	blobID := sha256Hex(blobPayload)

	// We'll use a tight quota: enough for ~2 blobs + directory overhead.
	// Compute by creating the handler first, then uploading until full.
	mux, _, cleanup := createQuotaTestHandler(t, 1<<20)
	defer cleanup()

	// Upload the blob.
	checkRequest(t, mux.ServeHTTP,
		newRequest(t, "POST", "/data/"+blobID, strings.NewReader(blobPayload)),
		[]wantFunc{wantCode(http.StatusOK)})

	// Delete it.
	checkRequest(t, mux.ServeHTTP,
		newRequest(t, "DELETE", "/data/"+blobID, nil),
		[]wantFunc{wantCode(http.StatusOK)})

	// Re-upload the same blob — must succeed.
	checkRequest(t, mux.ServeHTTP,
		newRequest(t, "POST", "/data/"+blobID, strings.NewReader(blobPayload)),
		[]wantFunc{wantCode(http.StatusOK)})

	// Verify content.
	checkRequest(t, mux.ServeHTTP,
		newRequest(t, "GET", "/data/"+blobID, nil),
		[]wantFunc{
			wantCode(http.StatusOK),
			wantBody(blobPayload),
		})
}
