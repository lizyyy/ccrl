package webui

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	fiber "github.com/gofiber/fiber/v2"
	"github.com/mudler/LocalAGI/core/state"
	"github.com/mudler/LocalAGI/services/filters"
)

// seedPoolFile writes a pool.json with one agent (test-agent) that has two
// regex filters. It returns the temp directory path (caller must clean up).
func seedPoolFile(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()

	regexCfg := filters.RegexFilterConfig{
		Name:         "allow-hello",
		Pattern:      `(?i)hello`,
		AllowOnMatch: true,
		IsTrigger:    false,
	}
	cfgBytes, _ := json.Marshal(regexCfg)

	pool := map[string]state.AgentConfig{
		"test-agent": {
			Name:   "test-agent",
			Model:  "gpt-4",
			APIURL: "http://localhost:11434",
			APIKey: "test-key",
			Filters: []state.FiltersConfig{
				{Type: filters.FilterRegex, Config: string(cfgBytes)},
			},
		},
	}
	data, err := json.MarshalIndent(pool, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "pool.json"), data, 0644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func newTestPool(t *testing.T, dir string) *state.AgentPool {
	t.Helper()
	pool, err := state.NewAgentPool(
		"gpt-4", "", "", "", "", "http://localhost:11434", "test-key", dir,
		nil, nil, nil, nil, "1m", false, nil,
	)
	if err != nil {
		t.Fatalf("NewAgentPool: %v", err)
	}
	return pool
}

func TestDryRunFiltersHandler_Success(t *testing.T) {
	dir := seedPoolFile(t)
	pool := newTestPool(t, dir)

	app := &App{App: fiber.New()}
	webapp := fiber.New()
	webapp.Post("/api/agent/:name/filters/dry-run", app.DryRunFilters(pool))

	body, _ := json.Marshal(map[string]string{"message": "Hello world"})
	req := httptest.NewRequest(http.MethodPost, "/api/agent/test-agent/filters/dry-run", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")

	resp, err := webapp.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		t.Fatalf("expected 200, got %d: %s", resp.StatusCode, string(b))
	}

	var result DryRunFiltersResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if result.AgentName != "test-agent" {
		t.Errorf("agent_name=%q", result.AgentName)
	}
	if len(result.Results) != 1 {
		t.Fatalf("expected 1 filter result, got %d", len(result.Results))
	}
	r := result.Results[0]
	if r.FilterName != "allow-hello" {
		t.Errorf("filter_name=%q", r.FilterName)
	}
	if !r.Evaluated {
		t.Error("expected evaluated=true")
	}
	if !r.Pass {
		t.Error("expected pass=true (hello matches)")
	}
	if !r.Matched {
		t.Error("expected matched=true")
	}
	if !result.OverallPass {
		t.Error("expected overall_pass=true")
	}
}

func TestDryRunFiltersHandler_AgentNotFound(t *testing.T) {
	dir := seedPoolFile(t)
	pool := newTestPool(t, dir)

	app := &App{App: fiber.New()}
	webapp := fiber.New()
	webapp.Post("/api/agent/:name/filters/dry-run", app.DryRunFilters(pool))

	body, _ := json.Marshal(map[string]string{"message": "hello"})
	req := httptest.NewRequest(http.MethodPost, "/api/agent/nonexistent/filters/dry-run", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")

	resp, err := webapp.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("expected 404, got %d", resp.StatusCode)
	}
}

func TestDryRunFiltersHandler_EmptyMessage(t *testing.T) {
	dir := seedPoolFile(t)
	pool := newTestPool(t, dir)

	app := &App{App: fiber.New()}
	webapp := fiber.New()
	webapp.Post("/api/agent/:name/filters/dry-run", app.DryRunFilters(pool))

	body, _ := json.Marshal(map[string]string{"message": ""})
	req := httptest.NewRequest(http.MethodPost, "/api/agent/test-agent/filters/dry-run", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")

	resp, err := webapp.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", resp.StatusCode)
	}
}

func TestDryRunFiltersHandler_InvalidBody(t *testing.T) {
	dir := seedPoolFile(t)
	pool := newTestPool(t, dir)

	app := &App{App: fiber.New()}
	webapp := fiber.New()
	webapp.Post("/api/agent/:name/filters/dry-run", app.DryRunFilters(pool))

	req := httptest.NewRequest(http.MethodPost, "/api/agent/test-agent/filters/dry-run", bytes.NewReader([]byte("not json")))
	req.Header.Set("Content-Type", "application/json")

	resp, err := webapp.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", resp.StatusCode)
	}
}

func TestDryRunFiltersHandler_OverallPassBlocked(t *testing.T) {
	// Seed a pool with a filter that blocks "hello"
	dir := t.TempDir()
	regexCfg := filters.RegexFilterConfig{
		Name:         "block-hello",
		Pattern:      `(?i)hello`,
		AllowOnMatch: false, // block when matched
		IsTrigger:    false,
	}
	cfgBytes, _ := json.Marshal(regexCfg)
	poolData := map[string]state.AgentConfig{
		"block-agent": {
			Name:   "block-agent",
			Model:  "gpt-4",
			APIURL: "http://localhost:11434",
			Filters: []state.FiltersConfig{
				{Type: filters.FilterRegex, Config: string(cfgBytes)},
			},
		},
	}
	data, _ := json.MarshalIndent(poolData, "", "  ")
	os.WriteFile(filepath.Join(dir, "pool.json"), data, 0644)

	pool := newTestPool(t, dir)
	app := &App{App: fiber.New()}
	webapp := fiber.New()
	webapp.Post("/api/agent/:name/filters/dry-run", app.DryRunFilters(pool))

	body, _ := json.Marshal(map[string]string{"message": "Hello there"})
	req := httptest.NewRequest(http.MethodPost, "/api/agent/block-agent/filters/dry-run", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")

	resp, err := webapp.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}

	var result DryRunFiltersResponse
	json.NewDecoder(resp.Body).Decode(&result)

	if result.OverallPass {
		t.Error("expected overall_pass=false (filter blocks matching messages)")
	}
	if result.Results[0].Pass {
		t.Error("expected per-filter pass=false")
	}
	if !result.Results[0].Matched {
		t.Error("expected matched=true (pattern matches)")
	}
}
