package webui

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/mudler/LocalAGI/webui/collections"
)

// ---------------------------------------------------------------------------
// mockBackend — configurable in-memory Backend for handler-level tests.
// ---------------------------------------------------------------------------

type mockBackend struct {
	mu sync.Mutex

	collections []string
	// per-collection refresh state
	refreshStatuses map[string]*collections.RefreshStatus
	refreshRunning  map[string]bool

	// configurable behaviours
	refreshErr          error   // if set, RefreshSources always returns this
	refreshNotSupported bool    // returns "not supported" error
	getStatusErr        error   // if set, GetRefreshStatus always returns this
}

func newMockBackend(colls []string) *mockBackend {
	return &mockBackend{
		collections:     colls,
		refreshStatuses: make(map[string]*collections.RefreshStatus),
		refreshRunning:  make(map[string]bool),
	}
}

func (m *mockBackend) collectionExists(name string) bool {
	for _, c := range m.collections {
		if c == name {
			return true
		}
	}
	return false
}

// ---- Backend interface implementation (stubs for unused methods) ----

func (m *mockBackend) ListCollections() ([]string, error)                       { return m.collections, nil }
func (m *mockBackend) CreateCollection(name string) error                       { return nil }
func (m *mockBackend) Upload(collection, filename string, fileBody io.Reader) (string, error) {
	return "", nil
}
func (m *mockBackend) ListEntries(collection string) ([]string, error)          { return nil, nil }
func (m *mockBackend) GetEntryContent(collection, entry string) (string, int, error) {
	return "", 0, nil
}
func (m *mockBackend) Search(collection, query string, maxResults int) ([]CollectionSearchResult, error) {
	return nil, nil
}
func (m *mockBackend) Reset(collection string) error                            { return nil }
func (m *mockBackend) DeleteEntry(collection, entry string) ([]string, error)   { return nil, nil }
func (m *mockBackend) AddSource(collection, url string, intervalMin int) error  { return nil }
func (m *mockBackend) RemoveSource(collection, url string) error                { return nil }
func (m *mockBackend) ListSources(collection string) ([]CollectionSourceInfo, error) {
	return nil, nil
}
func (m *mockBackend) EntryExists(collection, entry string) bool { return false }
func (m *mockBackend) GetEntryFilePath(collection, entry string) (string, error) {
	return "", nil
}

// ---- Refresh methods (core of the mock) ----

func (m *mockBackend) RefreshSources(collection string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if !m.collectionExists(collection) {
		return fmt.Errorf("collection not found: %s", collection)
	}
	if m.refreshNotSupported {
		return fmt.Errorf("not supported by this backend")
	}
	if m.refreshErr != nil {
		return m.refreshErr
	}
	if m.refreshRunning[collection] {
		return fmt.Errorf("refresh already in progress for collection: %s", collection)
	}

	m.refreshRunning[collection] = true
	now := time.Now()
	m.refreshStatuses[collection] = &collections.RefreshStatus{
		State:     collections.RefreshStateRunning,
		StartedAt: now,
	}

	// Simulate async completion after a short delay.
	go func() {
		time.Sleep(50 * time.Millisecond)
		m.mu.Lock()
		defer m.mu.Unlock()
		m.refreshRunning[collection] = false
		completed := time.Now()
		st := m.refreshStatuses[collection]
		st.CompletedAt = &completed
		st.State = collections.RefreshStateCompleted
		st.SourcesRefreshed = 3
	}()

	return nil
}

func (m *mockBackend) GetRefreshStatus(collection string) (*collections.RefreshStatus, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if !m.collectionExists(collection) {
		return nil, fmt.Errorf("collection not found: %s", collection)
	}
	if m.getStatusErr != nil {
		return nil, m.getStatusErr
	}
	st, ok := m.refreshStatuses[collection]
	if !ok {
		return nil, nil
	}
	cp := *st
	return &cp, nil
}

// ---------------------------------------------------------------------------
// Helper: build a Fiber app with collection routes mounted.
// ---------------------------------------------------------------------------

func setupTestApp(backend CollectionsBackend) *fiber.App {
	app := fiber.New()
	wapp := &App{}
	wapp.RegisterCollectionRoutes(app, nil, backend)
	return app
}

func parseBody(t *testing.T, resp *http.Response) collectionsAPIResponse {
	t.Helper()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("failed to read response body: %v", err)
	}
	var apiResp collectionsAPIResponse
	if err := json.Unmarshal(body, &apiResp); err != nil {
		t.Fatalf("failed to parse response JSON: %v\nbody: %s", err, string(body))
	}
	return apiResp
}

// ---------------------------------------------------------------------------
// Tests
// ---------------------------------------------------------------------------

func TestRefreshSources_Success(t *testing.T) {
	backend := newMockBackend([]string{"docs"})
	app := setupTestApp(backend)

	// POST /api/collections/docs/refresh
	req := httptest.NewRequest(http.MethodPost, "/api/collections/docs/refresh", nil)
	resp, err := app.Test(req, -1)
	if err != nil {
		t.Fatalf("app.Test failed: %v", err)
	}
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("expected 202 Accepted, got %d", resp.StatusCode)
	}
	apiResp := parseBody(t, resp)
	if !apiResp.Success {
		t.Fatalf("expected success=true, got %+v", apiResp)
	}

	// Wait for the simulated async completion.
	time.Sleep(100 * time.Millisecond)

	// GET /api/collections/docs/refresh
	req2 := httptest.NewRequest(http.MethodGet, "/api/collections/docs/refresh", nil)
	resp2, err := app.Test(req2, -1)
	if err != nil {
		t.Fatalf("app.Test failed: %v", err)
	}
	if resp2.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d", resp2.StatusCode)
	}
	apiResp2 := parseBody(t, resp2)
	if !apiResp2.Success {
		t.Fatalf("expected success=true, got %+v", apiResp2)
	}

	// Verify status data.
	data, ok := apiResp2.Data.(map[string]interface{})
	if !ok {
		t.Fatalf("expected data to be a map, got %T", apiResp2.Data)
	}
	if data["state"] != collections.RefreshStateCompleted {
		t.Errorf("expected state=completed, got %v", data["state"])
	}
	if int(data["sources_refreshed"].(float64)) != 3 {
		t.Errorf("expected sources_refreshed=3, got %v", data["sources_refreshed"])
	}
}

func TestRefreshSources_CollectionNotFound(t *testing.T) {
	backend := newMockBackend([]string{"docs"})
	app := setupTestApp(backend)

	// POST /api/collections/nonexistent/refresh
	req := httptest.NewRequest(http.MethodPost, "/api/collections/nonexistent/refresh", nil)
	resp, err := app.Test(req, -1)
	if err != nil {
		t.Fatalf("app.Test failed: %v", err)
	}
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 Not Found, got %d", resp.StatusCode)
	}
	apiResp := parseBody(t, resp)
	if apiResp.Success {
		t.Fatalf("expected success=false, got %+v", apiResp)
	}
	if apiResp.Error == nil || apiResp.Error.Code != errCodeNotFound {
		t.Errorf("expected error code NOT_FOUND, got %+v", apiResp.Error)
	}

	// Also test GET status on nonexistent collection.
	req2 := httptest.NewRequest(http.MethodGet, "/api/collections/nonexistent/refresh", nil)
	resp2, err := app.Test(req2, -1)
	if err != nil {
		t.Fatalf("app.Test failed: %v", err)
	}
	if resp2.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 Not Found for GET, got %d", resp2.StatusCode)
	}
}

func TestRefreshSources_BackendNotSupported(t *testing.T) {
	backend := newMockBackend([]string{"docs"})
	backend.refreshNotSupported = true
	app := setupTestApp(backend)

	req := httptest.NewRequest(http.MethodPost, "/api/collections/docs/refresh", nil)
	resp, err := app.Test(req, -1)
	if err != nil {
		t.Fatalf("app.Test failed: %v", err)
	}
	if resp.StatusCode != http.StatusNotImplemented {
		t.Fatalf("expected 501 Not Implemented, got %d", resp.StatusCode)
	}
	apiResp := parseBody(t, resp)
	if apiResp.Error == nil || apiResp.Error.Code != errCodeNotSupported {
		t.Errorf("expected error code NOT_SUPPORTED, got %+v", apiResp.Error)
	}
}

func TestRefreshSources_DuplicateTrigger(t *testing.T) {
	backend := newMockBackend([]string{"docs"})
	app := setupTestApp(backend)

	// First trigger should succeed (202).
	req1 := httptest.NewRequest(http.MethodPost, "/api/collections/docs/refresh", nil)
	resp1, err := app.Test(req1, -1)
	if err != nil {
		t.Fatalf("app.Test failed: %v", err)
	}
	if resp1.StatusCode != http.StatusAccepted {
		t.Fatalf("first trigger: expected 202, got %d", resp1.StatusCode)
	}

	// Second trigger while first is still running should be 409.
	req2 := httptest.NewRequest(http.MethodPost, "/api/collections/docs/refresh", nil)
	resp2, err := app.Test(req2, -1)
	if err != nil {
		t.Fatalf("app.Test failed: %v", err)
	}
	if resp2.StatusCode != http.StatusConflict {
		t.Fatalf("second trigger: expected 409 Conflict, got %d", resp2.StatusCode)
	}
	apiResp := parseBody(t, resp2)
	if apiResp.Error == nil || apiResp.Error.Code != errCodeConflict {
		t.Errorf("expected error code CONFLICT, got %+v", apiResp.Error)
	}

	// Verify status shows "running" while the first refresh hasn't completed.
	req3 := httptest.NewRequest(http.MethodGet, "/api/collections/docs/refresh", nil)
	resp3, err := app.Test(req3, -1)
	if err != nil {
		t.Fatalf("app.Test failed: %v", err)
	}
	apiResp3 := parseBody(t, resp3)
	data, ok := apiResp3.Data.(map[string]interface{})
	if !ok {
		t.Fatalf("expected data to be a map, got %T", apiResp3.Data)
	}
	if data["state"] != collections.RefreshStateRunning {
		t.Errorf("expected state=running, got %v", data["state"])
	}

	// Wait for completion, then trigger again — should succeed.
	time.Sleep(100 * time.Millisecond)
	req4 := httptest.NewRequest(http.MethodPost, "/api/collections/docs/refresh", nil)
	resp4, err := app.Test(req4, -1)
	if err != nil {
		t.Fatalf("app.Test failed: %v", err)
	}
	if resp4.StatusCode != http.StatusAccepted {
		t.Fatalf("after completion: expected 202, got %d", resp4.StatusCode)
	}
}

func TestGetRefreshStatus_NeverTriggered(t *testing.T) {
	backend := newMockBackend([]string{"docs"})
	app := setupTestApp(backend)

	req := httptest.NewRequest(http.MethodGet, "/api/collections/docs/refresh", nil)
	resp, err := app.Test(req, -1)
	if err != nil {
		t.Fatalf("app.Test failed: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d", resp.StatusCode)
	}
	apiResp := parseBody(t, resp)
	if !apiResp.Success {
		t.Fatalf("expected success=true, got %+v", apiResp)
	}
	data, ok := apiResp.Data.(map[string]interface{})
	if !ok {
		t.Fatalf("expected data to be a map, got %T", apiResp.Data)
	}
	if data["status"] != nil {
		t.Errorf("expected status=nil for never-triggered collection, got %v", data["status"])
	}
}
