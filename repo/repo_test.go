package repo

import (
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/minio/sha256-simd"
)

// errorReader is an io.Reader that always returns the given error.
type errorReader struct{ err error }

func (e errorReader) Read(_ []byte) (int, error) { return 0, e.err }

// newTestHandler creates a Handler backed by a temp directory and initialises
// the repo structure. The caller does NOT need to clean up.
func newTestHandler(t *testing.T) *Handler {
	t.Helper()
	dir := t.TempDir()
	h, err := New(dir, Options{
		Debug: true,
		// PanicOnError makes debugging easier in tests.
		// We disable it here because some tests intentionally trigger errors.
		PanicOnError: false,
	})
	if err != nil {
		t.Fatal(err)
	}

	// Initialise the repo directory structure.
	req := httptest.NewRequest(http.MethodPost, "/?create=true", nil)
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("createRepo: unexpected status %d", rr.Code)
	}
	return h
}

// assertNoTempFiles walks dir and fails the test if any .rest-server-temp
// file is found.
func assertNoTempFiles(t *testing.T, dir string) {
	t.Helper()
	err := filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if !info.IsDir() && strings.Contains(info.Name(), ".rest-server-temp") {
			t.Errorf("orphaned temp file found: %s", path)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk error: %v", err)
	}
}

// TestConcurrentSameBlobUpload verifies that concurrent uploads of the same
// blob do not corrupt each other and that no temporary files are left behind,
// even when some uploads fail mid-stream.
func TestConcurrentSameBlobUpload(t *testing.T) {
	h := newTestHandler(t)

	const blobData = "concurrent upload test data for blob integrity check"
	hash := sha256.Sum256([]byte(blobData))
	blobID := hex.EncodeToString(hash[:])
	blobPath := "/data/" + blobID

	const (
		nSuccess = 5
		nFail    = 5
	)

	var wg sync.WaitGroup
	startBarrier := make(chan struct{})

	// --- failing uploads (write some bytes, then error) ---
	for i := 0; i < nFail; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-startBarrier

			body := io.MultiReader(
				strings.NewReader("partial data from broken upload\n"),
				errorReader{err: io.ErrUnexpectedEOF},
			)
			req := httptest.NewRequest(http.MethodPost, blobPath, body)
			rr := httptest.NewRecorder()
			h.ServeHTTP(rr, req)
			if rr.Code != http.StatusBadRequest {
				t.Errorf("failing upload: want status 400, got %d", rr.Code)
			}
		}()
	}

	// --- successful uploads ---
	for i := 0; i < nSuccess; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-startBarrier

			req := httptest.NewRequest(http.MethodPost, blobPath, strings.NewReader(blobData))
			rr := httptest.NewRecorder()
			h.ServeHTTP(rr, req)
			// Accept 200 (first writer wins) or 403 (another writer already
			// created the blob before our Stat check — idempotent).
			if rr.Code != http.StatusOK && rr.Code != http.StatusForbidden {
				t.Errorf("successful upload: want status 200 or 403, got %d", rr.Code)
			}
		}()
	}

	// Release all goroutines at once to maximise contention.
	close(startBarrier)
	wg.Wait()

	// --- the blob must exist and contain the correct data ---
	getReq := httptest.NewRequest(http.MethodGet, blobPath, nil)
	getRR := httptest.NewRecorder()
	h.ServeHTTP(getRR, getReq)
	if getRR.Code != http.StatusOK {
		t.Fatalf("GET blob: unexpected status %d", getRR.Code)
	}
	if got := getRR.Body.String(); got != blobData {
		t.Fatalf("blob content mismatch:\nwant: %q\ngot:  %q", blobData, got)
	}

	// --- no orphaned temp files ---
	// The repo root is the handler's internal path; extract it.
	// We walk the entire temp directory tree.
	repoDir := filepath.Dir(filepath.Dir(getObjectPathForTest(h, blobID)))
	assertNoTempFiles(t, repoDir)
}

// getObjectPathForTest returns the expected filesystem path for a data blob.
// It duplicates the logic of Handler.getObjectPath so the test does not need
// to import unexported methods.
func getObjectPathForTest(h *Handler, blobID string) string {
	return filepath.Join(h.path, "data", blobID[:2], blobID)
}

// TestConcurrentUploadSlowFailure is a more controlled variant of the above:
// one slow, failing upload is interleaved with one fast, successful upload.
// It verifies that the slow failure does not delete the fast upload's blob.
func TestConcurrentUploadSlowFailure(t *testing.T) {
	h := newTestHandler(t)

	const blobData = "slow-failure interleaved upload test"
	hash := sha256.Sum256([]byte(blobData))
	blobID := hex.EncodeToString(hash[:])
	blobPath := "/data/" + blobID

	// firstRead is closed when the slow reader is first read from.
	// cont is closed when the slow reader should return its error.
	firstRead := make(chan struct{})
	var firstReadOnce sync.Once
	cont := make(chan struct{})

	slowBody := &slowFailReader{
		data:      []byte("some bytes before failure..."),
		firstRead: firstRead,
		once:      &firstReadOnce,
		cont:      cont,
		err:       io.ErrUnexpectedEOF,
	}

	var wg sync.WaitGroup

	// Slow failing upload.
	wg.Add(1)
	go func() {
		defer wg.Done()
		req := httptest.NewRequest(http.MethodPost, blobPath, slowBody)
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, req)
		if rr.Code != http.StatusBadRequest {
			t.Errorf("slow failing upload: want 400, got %d", rr.Code)
		}
	}()

	// Wait for the slow upload to start reading.
	<-firstRead

	// While the slow upload is blocked, perform a successful upload.
	req := httptest.NewRequest(http.MethodPost, blobPath, strings.NewReader(blobData))
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("fast upload: want 200, got %d", rr.Code)
	}

	// Verify the blob is readable.
	getReq := httptest.NewRequest(http.MethodGet, blobPath, nil)
	getRR := httptest.NewRecorder()
	h.ServeHTTP(getRR, getReq)
	if getRR.Code != http.StatusOK {
		t.Fatalf("GET after fast upload: want 200, got %d", getRR.Code)
	}
	if got := getRR.Body.String(); got != blobData {
		t.Fatalf("blob content: want %q, got %q", blobData, got)
	}

	// Now unblock the slow upload so it can fail and clean up.
	close(cont)
	wg.Wait()

	// The blob must STILL be intact after the slow failure completes.
	getReq2 := httptest.NewRequest(http.MethodGet, blobPath, nil)
	getRR2 := httptest.NewRecorder()
	h.ServeHTTP(getRR2, getReq2)
	if getRR2.Code != http.StatusOK {
		t.Fatalf("GET after slow failure: want 200, got %d", getRR2.Code)
	}
	if got := getRR2.Body.String(); got != blobData {
		t.Fatalf("blob content after slow failure: want %q, got %q", blobData, got)
	}

	// No orphaned temp files.
	repoDir := filepath.Dir(filepath.Dir(getObjectPathForTest(h, blobID)))
	assertNoTempFiles(t, repoDir)
}

// slowFailReader returns data, then blocks until cont is closed, and finally
// returns err. It signals firstRead on the first Read call.
type slowFailReader struct {
	data      []byte
	offset    int
	firstRead chan struct{}
	once      *sync.Once
	cont      chan struct{}
	err       error
}

func (s *slowFailReader) Read(p []byte) (int, error) {
	s.once.Do(func() { close(s.firstRead) })

	if s.offset < len(s.data) {
		n := copy(p, s.data[s.offset:])
		s.offset += n
		return n, nil
	}

	// Data exhausted; block until told to continue, then fail.
	<-s.cont
	return 0, s.err
}

// TestSaveConfigCleansUpOnWriteError verifies that a failed config upload
// does not leave a corrupt config file on disk.
func TestSaveConfigCleansUpOnWriteError(t *testing.T) {
	h := newTestHandler(t)

	body := io.MultiReader(
		strings.NewReader("partial config data"),
		errorReader{err: io.ErrUnexpectedEOF},
	)
	req := httptest.NewRequest(http.MethodPost, "/config", body)
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code == http.StatusOK {
		t.Fatal("expected config save to fail")
	}

	// The config file must NOT exist on disk.
	cfgPath := filepath.Join(h.path, "config")
	if _, err := os.Stat(cfgPath); !os.IsNotExist(err) {
		t.Fatalf("corrupt config file left behind (stat err: %v)", err)
	}
}

// TestListBlobsFiltersOrphanedTempFiles places a fake temp file in the repo
// and verifies it does not appear in V1 or V2 blob listings.
func TestListBlobsFiltersOrphanedTempFiles(t *testing.T) {
	h := newTestHandler(t)

	// Upload a valid blob so the data/XX directory exists.
	const blobData = "listing filter test"
	hash := sha256.Sum256([]byte(blobData))
	blobID := hex.EncodeToString(hash[:])

	req := httptest.NewRequest(http.MethodPost, "/data/"+blobID, strings.NewReader(blobData))
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("upload: want 200, got %d", rr.Code)
	}

	// Plant an orphaned temp file next to the blob.
	blobDir := filepath.Join(h.path, "data", blobID[:2])
	orphan := filepath.Join(blobDir, blobID+".rest-server-temp12345")
	if err := os.WriteFile(orphan, []byte("orphan"), 0o600); err != nil {
		t.Fatal(err)
	}

	// Also plant one in a non-hashed type directory (keys).
	keysDir := filepath.Join(h.path, "keys")
	keysOrphan := filepath.Join(keysDir, "abc123.rest-server-temp99999")
	if err := os.WriteFile(keysOrphan, []byte("orphan"), 0o600); err != nil {
		t.Fatal(err)
	}

	// V1 listing of /data/ must not contain the temp file name.
	for _, accept := range []string{"", mimeTypeAPIV2} {
		t.Run("v1v2_"+accept, func(t *testing.T) {
			listReq := httptest.NewRequest(http.MethodGet, "/data/", nil)
			if accept != "" {
				listReq.Header.Set("Accept", accept)
			}
			listRR := httptest.NewRecorder()
			h.ServeHTTP(listRR, listReq)
			if listRR.Code != http.StatusOK {
				t.Fatalf("list: want 200, got %d", listRR.Code)
			}
			body := listRR.Body.String()
			if strings.Contains(body, ".rest-server-temp") {
				t.Errorf("listing contains temp file: %s", body)
			}
		})
	}

	// V1 listing of /keys/ must not contain the temp file name.
	listReq := httptest.NewRequest(http.MethodGet, "/keys/", nil)
	listRR := httptest.NewRecorder()
	h.ServeHTTP(listRR, listReq)
	if listRR.Code != http.StatusOK {
		t.Fatalf("list keys: want 200, got %d", listRR.Code)
	}
	body := listRR.Body.String()
	if strings.Contains(body, ".rest-server-temp") {
		t.Errorf("keys listing contains temp file: %s", body)
	}
}
