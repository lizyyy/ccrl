package restserver

import (
	"crypto/rand"
	"encoding/hex"
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/minio/sha256-simd"
)

// generateTestBlob creates random data of the given size and returns
// the data as a string and its SHA-256 hash as a hex string.
func generateTestBlob(t *testing.T, size int) (string, string) {
	t.Helper()
	buf := make([]byte, size)
	if _, err := io.ReadFull(rand.Reader, buf); err != nil {
		t.Fatal(err)
	}
	hash := sha256.Sum256(buf)
	return string(buf), hex.EncodeToString(hash[:])
}

// newBlobUpload creates a POST request with an explicit Content-Length header.
// httptest does not populate the header map from req.ContentLength, but the
// quota WrapWriter reads it from the header, so we set it manually to match
// real HTTP client behaviour.
func newBlobUpload(t testing.TB, path, body string) *http.Request {
	t.Helper()
	req := newRequest(t, "POST", path, strings.NewReader(body))
	req.Header.Set("Content-Length", strconv.FormatInt(int64(len(body)), 10))
	return req
}

// setupQuotaTest creates a handler with quota enabled and a ready-to-use repo.
func setupQuotaTest(t *testing.T, maxRepoSize int64) http.Handler {
	t.Helper()
	tempdir := t.TempDir()
	conf := &Server{
		Path:         tempdir,
		NoAuth:       true,
		Debug:        true,
		MaxRepoSize:  maxRepoSize,
		PanicOnError: true,
	}
	mux, err := NewHandler(conf)
	if err != nil {
		t.Fatal(err)
	}
	checkRequest(t, mux.ServeHTTP,
		newRequest(t, "POST", "/?create=true", nil),
		[]wantFunc{wantCode(http.StatusOK)})
	return mux
}

// TestQuotaNormalUpload verifies that a blob within the quota limit
// can be uploaded and read back.
func TestQuotaNormalUpload(t *testing.T) {
	mux := setupQuotaTest(t, 1<<20) // 1 MiB

	data, hash := generateTestBlob(t, 256)

	checkRequest(t, mux.ServeHTTP,
		newBlobUpload(t, "/data/"+hash, data),
		[]wantFunc{wantCode(http.StatusOK)})

	checkRequest(t, mux.ServeHTTP,
		newRequest(t, "GET", "/data/"+hash, nil),
		[]wantFunc{
			wantCode(http.StatusOK),
			wantBody(data),
		})
}

// TestQuotaExceeded verifies that uploading a blob larger than the
// remaining quota returns 507 Insufficient Storage, and that a
// rejected upload does not consume any quota.
func TestQuotaExceeded(t *testing.T) {
	mux := setupQuotaTest(t, 1<<20) // 1 MiB

	// blob larger than the entire quota → 507 via Content-Length early check
	bigData, bigHash := generateTestBlob(t, 2<<20) // 2 MiB
	checkRequest(t, mux.ServeHTTP,
		newBlobUpload(t, "/data/"+bigHash, bigData),
		[]wantFunc{wantCode(http.StatusInsufficientStorage)})

	// a small upload must still work — the rejected request must not consume quota
	smallData, smallHash := generateTestBlob(t, 256)
	checkRequest(t, mux.ServeHTTP,
		newBlobUpload(t, "/data/"+smallHash, smallData),
		[]wantFunc{wantCode(http.StatusOK)})
}

// TestQuotaHashMismatchRollback verifies that when an upload fails due
// to a content hash mismatch, the consumed quota is rolled back so the
// space can be reused.
func TestQuotaHashMismatchRollback(t *testing.T) {
	const maxSize = 1 << 20 // 1 MiB
	const blobSize = 600_000

	mux := setupQuotaTest(t, maxSize)

	data, hash := generateTestBlob(t, blobSize)

	// upload with wrong content (hash mismatch) → 400
	checkRequest(t, mux.ServeHTTP,
		newBlobUpload(t, "/data/"+hash, data+"broken"),
		[]wantFunc{wantCode(http.StatusBadRequest)})

	// space must have been rolled back, so the correct upload succeeds
	checkRequest(t, mux.ServeHTTP,
		newBlobUpload(t, "/data/"+hash, data),
		[]wantFunc{wantCode(http.StatusOK)})

	// verify quota was actually consumed by the successful upload:
	// a second large blob must be rejected
	data2, hash2 := generateTestBlob(t, blobSize)
	checkRequest(t, mux.ServeHTTP,
		newBlobUpload(t, "/data/"+hash2, data2),
		[]wantFunc{wantCode(http.StatusInsufficientStorage)})
}

// TestQuotaDeleteFreesSpace verifies that deleting a blob releases its
// quota so that new blobs can be uploaded in the freed space.
func TestQuotaDeleteFreesSpace(t *testing.T) {
	const maxSize = 1 << 20 // 1 MiB
	const blobSize = 600_000

	mux := setupQuotaTest(t, maxSize)

	data1, hash1 := generateTestBlob(t, blobSize)
	data2, hash2 := generateTestBlob(t, blobSize)

	// first upload succeeds
	checkRequest(t, mux.ServeHTTP,
		newBlobUpload(t, "/data/"+hash1, data1),
		[]wantFunc{wantCode(http.StatusOK)})

	// second upload fails — not enough space
	checkRequest(t, mux.ServeHTTP,
		newBlobUpload(t, "/data/"+hash2, data2),
		[]wantFunc{wantCode(http.StatusInsufficientStorage)})

	// delete first blob to free space
	checkRequest(t, mux.ServeHTTP,
		newRequest(t, "DELETE", "/data/"+hash1, nil),
		[]wantFunc{wantCode(http.StatusOK)})

	// now the second upload succeeds
	checkRequest(t, mux.ServeHTTP,
		newBlobUpload(t, "/data/"+hash2, data2),
		[]wantFunc{wantCode(http.StatusOK)})

	// verify the blob is readable
	checkRequest(t, mux.ServeHTTP,
		newRequest(t, "GET", "/data/"+hash2, nil),
		[]wantFunc{
			wantCode(http.StatusOK),
			wantBody(data2),
		})
}
