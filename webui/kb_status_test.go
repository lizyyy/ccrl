package webui

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/mudler/LocalAGI/core/agent"
	"github.com/mudler/LocalAGI/core/state"
	"github.com/mudler/LocalAGI/core/types"
)

// ---------------------------------------------------------------------------
// Mock RAGDB — satisfies agent.RAGDB with no-ops so the pool can wire KB
// without needing a real vector store.
// ---------------------------------------------------------------------------

type mockRAGDB struct{}

func (m *mockRAGDB) Store(s string) error                              { return nil }
func (m *mockRAGDB) Reset() error                                      { return nil }
func (m *mockRAGDB) Search(s string, n int) ([]string, error)          { return nil, nil }
func (m *mockRAGDB) Count() int                                        { return 0 }

var _ agent.RAGDB = (*mockRAGDB)(nil)

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

func newTestPool(t *testing.T) *state.AgentPool {
	t.Helper()
	dir := t.TempDir()
	pool, err := state.NewAgentPool(
		"test-model", "", "", "", "",
		"http://127.0.0.1:1", // unreachable dummy LLM URL
		"",
		dir,
		func(*state.AgentConfig) func(ctx context.Context, p *state.AgentPool) []types.Action {
			return func(_ context.Context, _ *state.AgentPool) []types.Action { return nil }
		},
		func(*state.AgentConfig) []state.Connector { return nil },
		func(*state.AgentConfig) func(ctx context.Context, p *state.AgentPool) []agent.DynamicPrompt {
			return func(_ context.Context, _ *state.AgentPool) []agent.DynamicPrompt { return nil }
		},
		func(*state.AgentConfig) types.JobFilters { return nil },
		"5m",
		false,
		nil,
	)
	if err != nil {
		t.Fatalf("NewAgentPool: %v", err)
	}
	return pool
}

// newTestApp creates a minimal webui App suitable for handler-level tests.
// If localRAGURL is non-empty, app.config.LocalRAGURL is set (which makes the
// KB status handler report backend="external_localrag").
func newTestApp(t *testing.T, pool *state.AgentPool, localRAGURL string) *App {
	t.Helper()
	opts := []Option{
		WithPool(pool),
		WithLLMAPIUrl("http://127.0.0.1:1"),
		WithLLMModel("test-model"),
		WithStateDir(t.TempDir()),
		WithCollectionDBPath(t.TempDir()),
		WithFileAssets(t.TempDir()),
	}
	if localRAGURL != "" {
		opts = append(opts, WithLocalRAGURL(localRAGURL))
	}
	return NewApp(opts...)
}

// doGet fires a GET request against the in-process Fiber app and returns
// the status code plus the decoded kbStatusResponse.
func doGet(t *testing.T, app *App, path string) (int, kbStatusResponse) {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	resp, err := app.Test(req, -1)
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	var result kbStatusResponse
	if err := json.Unmarshal(body, &result); err != nil {
		t.Fatalf("unmarshal (%d): %v — body: %s", resp.StatusCode, err, body)
	}
	return resp.StatusCode, result
}

// ---------------------------------------------------------------------------
// Tests
// ---------------------------------------------------------------------------

func TestKBStatus_Disabled(t *testing.T) {
	pool := newTestPool(t)
	defer pool.StopAll()

	// Create agent with enable_kb=false (default).
	err := pool.CreateAgent("kb-off", &state.AgentConfig{
		Name: "kb-off",
	})
	if err != nil {
		t.Fatalf("CreateAgent: %v", err)
	}

	app := newTestApp(t, pool, "")
	code, res := doGet(t, app, "/api/agent/kb-off/kb-status")

	if code != http.StatusOK {
		t.Fatalf("expected 200, got %d", code)
	}
	if res.Enabled {
		t.Error("expected enabled=false")
	}
	if res.Active {
		t.Error("expected active=false")
	}
	if res.Backend != "none" {
		t.Errorf("expected backend=none, got %q", res.Backend)
	}
	if res.UnavailableReason != "knowledge_base_not_enabled" {
		t.Errorf("expected reason=knowledge_base_not_enabled, got %q", res.UnavailableReason)
	}
}

func TestKBStatus_DefaultKBResults(t *testing.T) {
	pool := newTestPool(t)
	defer pool.StopAll()

	// Provide a mock RAG provider so the agent gets a non-nil ragDB.
	pool.SetRAGProvider(func(name, url, key string) (agent.RAGDB, state.KBCompactionClient, bool) {
		return &mockRAGDB{}, nil, true
	})

	// enable_kb=true, kb_results unset (0) → should default to 5.
	err := pool.CreateAgent("kb-default", &state.AgentConfig{
		Name:                "kb-default",
		EnableKnowledgeBase: true,
	})
	if err != nil {
		t.Fatalf("CreateAgent: %v", err)
	}

	app := newTestApp(t, pool, "")
	code, res := doGet(t, app, "/api/agent/kb-default/kb-status")

	if code != http.StatusOK {
		t.Fatalf("expected 200, got %d", code)
	}
	if !res.Enabled {
		t.Error("expected enabled=true")
	}
	if !res.Active {
		t.Errorf("expected active=true, reason=%q", res.UnavailableReason)
	}
	if res.ResultLimit != 5 {
		t.Errorf("expected result_limit=5, got %d", res.ResultLimit)
	}
	if res.AccessMode != "auto_search" {
		t.Errorf("expected access_mode=auto_search, got %q", res.AccessMode)
	}
	if res.Backend != "internal_collections" {
		t.Errorf("expected backend=internal_collections, got %q", res.Backend)
	}
}

func TestKBStatus_KBAsTools(t *testing.T) {
	pool := newTestPool(t)
	defer pool.StopAll()

	pool.SetRAGProvider(func(name, url, key string) (agent.RAGDB, state.KBCompactionClient, bool) {
		return &mockRAGDB{}, nil, true
	})

	err := pool.CreateAgent("kb-tools", &state.AgentConfig{
		Name:                "kb-tools",
		EnableKnowledgeBase: true,
		KBAsTools:           true,
	})
	if err != nil {
		t.Fatalf("CreateAgent: %v", err)
	}

	app := newTestApp(t, pool, "")
	code, res := doGet(t, app, "/api/agent/kb-tools/kb-status")

	if code != http.StatusOK {
		t.Fatalf("expected 200, got %d", code)
	}
	if !res.Enabled {
		t.Error("expected enabled=true")
	}
	if !res.Active {
		t.Errorf("expected active=true, reason=%q", res.UnavailableReason)
	}
	// When KBAsTools=true and KBAutoSearch is not explicitly set (false),
	// the pool does NOT force auto_search on — it stays off. So access_mode is "tools".
	if res.AccessMode != "tools" {
		t.Errorf("expected access_mode=tools, got %q", res.AccessMode)
	}
}

func TestKBStatus_ExternalLocalRAG(t *testing.T) {
	pool := newTestPool(t)
	defer pool.StopAll()

	pool.SetRAGProvider(func(name, url, key string) (agent.RAGDB, state.KBCompactionClient, bool) {
		return &mockRAGDB{}, nil, true
	})

	err := pool.CreateAgent("kb-ext", &state.AgentConfig{
		Name:                "kb-ext",
		EnableKnowledgeBase: true,
		LocalRAGURL:         "http://localrag:8080",
	})
	if err != nil {
		t.Fatalf("CreateAgent: %v", err)
	}

	app := newTestApp(t, pool, "")
	code, res := doGet(t, app, "/api/agent/kb-ext/kb-status")

	if code != http.StatusOK {
		t.Fatalf("expected 200, got %d", code)
	}
	if res.Backend != "external_localrag" {
		t.Errorf("expected backend=external_localrag, got %q", res.Backend)
	}
}

func TestKBStatus_ExternalLocalRAG_AppLevel(t *testing.T) {
	pool := newTestPool(t)
	defer pool.StopAll()

	pool.SetRAGProvider(func(name, url, key string) (agent.RAGDB, state.KBCompactionClient, bool) {
		return &mockRAGDB{}, nil, true
	})

	err := pool.CreateAgent("kb-ext2", &state.AgentConfig{
		Name:                "kb-ext2",
		EnableKnowledgeBase: true,
	})
	if err != nil {
		t.Fatalf("CreateAgent: %v", err)
	}

	// Set LocalRAGURL at the app (pool-global) level.
	app := newTestApp(t, pool, "http://global-localrag:8080")
	code, res := doGet(t, app, "/api/agent/kb-ext2/kb-status")

	if code != http.StatusOK {
		t.Fatalf("expected 200, got %d", code)
	}
	if res.Backend != "external_localrag" {
		t.Errorf("expected backend=external_localrag, got %q", res.Backend)
	}
}

func TestKBStatus_CustomKBResults(t *testing.T) {
	pool := newTestPool(t)
	defer pool.StopAll()

	pool.SetRAGProvider(func(name, url, key string) (agent.RAGDB, state.KBCompactionClient, bool) {
		return &mockRAGDB{}, nil, true
	})

	err := pool.CreateAgent("kb-custom", &state.AgentConfig{
		Name:                 "kb-custom",
		EnableKnowledgeBase:  true,
		KnowledgeBaseResults: 10,
	})
	if err != nil {
		t.Fatalf("CreateAgent: %v", err)
	}

	app := newTestApp(t, pool, "")
	code, res := doGet(t, app, "/api/agent/kb-custom/kb-status")

	if code != http.StatusOK {
		t.Fatalf("expected 200, got %d", code)
	}
	if res.ResultLimit != 10 {
		t.Errorf("expected result_limit=10, got %d", res.ResultLimit)
	}
}

func TestKBStatus_AgentNotFound(t *testing.T) {
	pool := newTestPool(t)
	defer pool.StopAll()

	app := newTestApp(t, pool, "")
	req := httptest.NewRequest(http.MethodGet, "/api/agent/nonexistent/kb-status", nil)
	resp, err := app.Test(req, -1)
	if err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("expected 404, got %d", resp.StatusCode)
	}
}
