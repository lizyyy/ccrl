package webui

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/mudler/LocalAGI/webui/collections"
)

// mockRefreshBackend implements collections.Backend with configurable
// RefreshSources / RefreshStatus behaviour. Every other method panics — tests
// must not call them.
type mockRefreshBackend struct {
	refreshSourcesFn func(string) error
	refreshStatusFn  func(string) (*collections.RefreshResult, error)
}

func (m *mockRefreshBackend) ListCollections() ([]string, error)   { panic("not called") }
func (m *mockRefreshBackend) CreateCollection(string) error        { panic("not called") }
func (m *mockRefreshBackend) Upload(string, string, io.Reader) (string, error) {
	panic("not called")
}
func (m *mockRefreshBackend) ListEntries(string) ([]string, error) { panic("not called") }
func (m *mockRefreshBackend) GetEntryContent(string, string) (string, int, error) {
	panic("not called")
}
func (m *mockRefreshBackend) Search(string, string, int) ([]collections.SearchResult, error) {
	panic("not called")
}
func (m *mockRefreshBackend) Reset(string) error                         { panic("not called") }
func (m *mockRefreshBackend) DeleteEntry(string, string) ([]string, error) { panic("not called") }
func (m *mockRefreshBackend) AddSource(string, string, int) error        { panic("not called") }
func (m *mockRefreshBackend) RemoveSource(string, string) error          { panic("not called") }
func (m *mockRefreshBackend) ListSources(string) ([]collections.SourceInfo, error) {
	panic("not called")
}
func (m *mockRefreshBackend) EntryExists(string, string) bool            { panic("not called") }
func (m *mockRefreshBackend) GetEntryFilePath(string, string) (string, error) {
	panic("not called")
}

func (m *mockRefreshBackend) RefreshSources(collection string) error {
	return m.refreshSourcesFn(collection)
}

func (m *mockRefreshBackend) RefreshStatus(collection string) (*collections.RefreshResult, error) {
	return m.refreshStatusFn(collection)
}

// setupRefreshApp creates a minimal Fiber app with only the refresh routes
// registered, returning the app for testing.
func setupRefreshApp(backend collections.Backend) *fiber.App {
	fiberApp := fiber.New()
	app := &App{}
	fiberApp.Post("/api/collections/:name/refresh", app.refreshSources(backend))
	fiberApp.Get("/api/collections/:name/refresh", app.refreshStatus(backend))
	return fiberApp
}

// parseAPIResponse is a helper that reads and parses a collectionsAPIResponse
// from an http.Response body.
func parseAPIResponse(t *testing.T, resp *http.Response) collectionsAPIResponse {
	t.Helper()
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("failed to read response body: %v", err)
	}
	var result collectionsAPIResponse
	if err := json.Unmarshal(body, &result); err != nil {
		t.Fatalf("failed to parse response JSON: %v\nbody: %s", err, string(body))
	}
	return result
}

func TestRefreshSources_Success(t *testing.T) {
	backend := &mockRefreshBackend{
		refreshSourcesFn: func(collection string) error {
			if collection != "testcol" {
				t.Errorf("unexpected collection: %s", collection)
			}
			return nil
		},
	}

	app := setupRefreshApp(backend)
	req := httptest.NewRequest(http.MethodPost, "/api/collections/testcol/refresh", nil)
	resp, err := app.Test(req, -1)
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}

	if resp.StatusCode != http.StatusAccepted {
		t.Errorf("expected status %d, got %d", http.StatusAccepted, resp.StatusCode)
	}

	result := parseAPIResponse(t, resp)
	if !result.Success {
		t.Error("expected success=true")
	}
	data, ok := result.Data.(map[string]interface{})
	if !ok {
		t.Fatal("expected data to be a map")
	}
	if data["collection"] != "testcol" {
		t.Errorf("expected collection=testcol, got %v", data["collection"])
	}
	if _, ok := data["triggered_at"]; !ok {
		t.Error("expected triggered_at in response data")
	}
}

func TestRefreshSources_CollectionNotFound(t *testing.T) {
	backend := &mockRefreshBackend{
		refreshSourcesFn: func(collection string) error {
			return fmt.Errorf("collection not found: %s", collection)
		},
	}

	app := setupRefreshApp(backend)
	req := httptest.NewRequest(http.MethodPost, "/api/collections/missing/refresh", nil)
	resp, err := app.Test(req, -1)
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}

	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("expected status %d, got %d", http.StatusNotFound, resp.StatusCode)
	}

	result := parseAPIResponse(t, resp)
	if result.Success {
		t.Error("expected success=false")
	}
	if result.Error == nil || result.Error.Code != errCodeNotFound {
		t.Errorf("expected error code %s, got %+v", errCodeNotFound, result.Error)
	}
}

func TestRefreshSources_BackendNotSupported(t *testing.T) {
	backend := &mockRefreshBackend{
		refreshSourcesFn: func(collection string) error {
			return fmt.Errorf("RefreshSources is not supported via HTTP backend")
		},
	}

	app := setupRefreshApp(backend)
	req := httptest.NewRequest(http.MethodPost, "/api/collections/testcol/refresh", nil)
	resp, err := app.Test(req, -1)
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}

	if resp.StatusCode != http.StatusNotImplemented {
		t.Errorf("expected status %d, got %d", http.StatusNotImplemented, resp.StatusCode)
	}

	result := parseAPIResponse(t, resp)
	if result.Success {
		t.Error("expected success=false")
	}
}

func TestRefreshSources_AlreadyInProgress(t *testing.T) {
	backend := &mockRefreshBackend{
		refreshSourcesFn: func(collection string) error {
			return fmt.Errorf("refresh already in progress for collection: %s", collection)
		},
	}

	app := setupRefreshApp(backend)
	req := httptest.NewRequest(http.MethodPost, "/api/collections/testcol/refresh", nil)
	resp, err := app.Test(req, -1)
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}

	if resp.StatusCode != http.StatusConflict {
		t.Errorf("expected status %d, got %d", http.StatusConflict, resp.StatusCode)
	}

	result := parseAPIResponse(t, resp)
	if result.Success {
		t.Error("expected success=false")
	}
	if result.Error == nil || result.Error.Code != errCodeConflict {
		t.Errorf("expected error code %s, got %+v", errCodeConflict, result.Error)
	}
}

func TestRefreshStatus_Success(t *testing.T) {
	now := time.Now().Truncate(time.Second)
	completed := now.Add(2 * time.Second)
	backend := &mockRefreshBackend{
		refreshStatusFn: func(collection string) (*collections.RefreshResult, error) {
			return &collections.RefreshResult{
				Status:      "completed",
				StartedAt:   now,
				CompletedAt: &completed,
				SourceCount: 3,
			}, nil
		},
	}

	app := setupRefreshApp(backend)
	req := httptest.NewRequest(http.MethodGet, "/api/collections/testcol/refresh", nil)
	resp, err := app.Test(req, -1)
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}

	if resp.StatusCode != http.StatusOK {
		t.Errorf("expected status %d, got %d", http.StatusOK, resp.StatusCode)
	}

	result := parseAPIResponse(t, resp)
	if !result.Success {
		t.Error("expected success=true")
	}
	data, ok := result.Data.(map[string]interface{})
	if !ok {
		t.Fatal("expected data to be a map")
	}
	if data["status"] != "completed" {
		t.Errorf("expected status=completed, got %v", data["status"])
	}
	if data["source_count"] != float64(3) {
		t.Errorf("expected source_count=3, got %v", data["source_count"])
	}
	if _, ok := data["completed_at"]; !ok {
		t.Error("expected completed_at in response data")
	}
}

func TestRefreshStatus_CollectionNotFound(t *testing.T) {
	backend := &mockRefreshBackend{
		refreshStatusFn: func(collection string) (*collections.RefreshResult, error) {
			return nil, fmt.Errorf("collection not found: %s", collection)
		},
	}

	app := setupRefreshApp(backend)
	req := httptest.NewRequest(http.MethodGet, "/api/collections/missing/refresh", nil)
	resp, err := app.Test(req, -1)
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}

	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("expected status %d, got %d", http.StatusNotFound, resp.StatusCode)
	}
}

func TestRefreshStatus_NoRefreshTriggered(t *testing.T) {
	backend := &mockRefreshBackend{
		refreshStatusFn: func(collection string) (*collections.RefreshResult, error) {
			return nil, nil // no refresh has ever been triggered
		},
	}

	app := setupRefreshApp(backend)
	req := httptest.NewRequest(http.MethodGet, "/api/collections/testcol/refresh", nil)
	resp, err := app.Test(req, -1)
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}

	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("expected status %d, got %d", http.StatusNotFound, resp.StatusCode)
	}

	result := parseAPIResponse(t, resp)
	if result.Success {
		t.Error("expected success=false")
	}
}

func TestRefreshStatus_BackendNotSupported(t *testing.T) {
	backend := &mockRefreshBackend{
		refreshStatusFn: func(collection string) (*collections.RefreshResult, error) {
			return nil, fmt.Errorf("RefreshStatus is not supported via HTTP backend")
		},
	}

	app := setupRefreshApp(backend)
	req := httptest.NewRequest(http.MethodGet, "/api/collections/testcol/refresh", nil)
	resp, err := app.Test(req, -1)
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}

	if resp.StatusCode != http.StatusNotImplemented {
		t.Errorf("expected status %d, got %d", http.StatusNotImplemented, resp.StatusCode)
	}
}
