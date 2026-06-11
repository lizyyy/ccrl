package localagi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestListAgents(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("expected GET, got %s", r.Method)
		}
		if r.URL.Path != "/api/agents" {
			t.Errorf("expected /api/agents, got %s", r.URL.Path)
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"agents":     []string{"agent1", "agent2"},
			"agentCount": 2,
			"statuses":   map[string]bool{"agent1": true, "agent2": false},
		})
	}))
	defer server.Close()

	client := NewClient(server.URL, "test-key", 30*time.Second)
	agents, err := client.ListAgents()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(agents) != 2 {
		t.Errorf("expected 2 agents, got %d", len(agents))
	}
	if agents[0] != "agent1" || agents[1] != "agent2" {
		t.Errorf("unexpected agents: %v", agents)
	}
}

func TestGetAgentConfig(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("expected GET, got %s", r.Method)
		}
		if r.URL.Path != "/api/agent/test-agent/config" {
			t.Errorf("expected /api/agent/test-agent/config, got %s", r.URL.Path)
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(AgentConfig{
			Name:    "test-agent",
			Actions: []string{"action1"},
		})
	}))
	defer server.Close()

	client := NewClient(server.URL, "test-key", 30*time.Second)
	config, err := client.GetAgentConfig("test-agent")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if config.Name != "test-agent" {
		t.Errorf("expected name test-agent, got %s", config.Name)
	}
}

func TestGetAgentConfigWithURLEscaping(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// r.URL.Path is decoded, r.URL.RawPath preserves encoding
		if r.URL.Path != "/api/agent/test/agent/config" {
			t.Errorf("expected decoded path /api/agent/test/agent/config, got %s", r.URL.Path)
		}
		if r.URL.RawPath != "/api/agent/test%2Fagent/config" {
			t.Errorf("expected raw path /api/agent/test%%2Fagent/config, got %s", r.URL.RawPath)
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(AgentConfig{Name: "test/agent"})
	}))
	defer server.Close()

	client := NewClient(server.URL, "test-key", 30*time.Second)
	_, err := client.GetAgentConfig("test/agent")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestCreateAgent(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("expected POST, got %s", r.Method)
		}
		if r.URL.Path != "/api/agent/create" {
			t.Errorf("expected /api/agent/create, got %s", r.URL.Path)
		}

		var config AgentConfig
		if err := json.NewDecoder(r.Body).Decode(&config); err != nil {
			t.Errorf("failed to decode request body: %v", err)
		}
		if config.Name != "new-agent" {
			t.Errorf("expected name new-agent, got %s", config.Name)
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
	}))
	defer server.Close()

	client := NewClient(server.URL, "test-key", 30*time.Second)
	err := client.CreateAgent(&AgentConfig{Name: "new-agent"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestUpdateAgentConfig(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut {
			t.Errorf("expected PUT, got %s", r.Method)
		}
		if r.URL.Path != "/api/agent/test-agent/config" {
			t.Errorf("expected /api/agent/test-agent/config, got %s", r.URL.Path)
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
	}))
	defer server.Close()

	client := NewClient(server.URL, "test-key", 30*time.Second)
	err := client.UpdateAgentConfig("test-agent", &AgentConfig{Name: "test-agent"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestDeleteAgent(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete {
			t.Errorf("expected DELETE, got %s", r.Method)
		}
		if r.URL.Path != "/api/agent/test-agent" {
			t.Errorf("expected /api/agent/test-agent, got %s", r.URL.Path)
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
	}))
	defer server.Close()

	client := NewClient(server.URL, "test-key", 30*time.Second)
	err := client.DeleteAgent("test-agent")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestPauseAgent(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut {
			t.Errorf("expected PUT, got %s", r.Method)
		}
		if r.URL.Path != "/api/agent/test-agent/pause" {
			t.Errorf("expected /api/agent/test-agent/pause, got %s", r.URL.Path)
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
	}))
	defer server.Close()

	client := NewClient(server.URL, "test-key", 30*time.Second)
	err := client.PauseAgent("test-agent")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestStartAgent(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut {
			t.Errorf("expected PUT, got %s", r.Method)
		}
		if r.URL.Path != "/api/agent/test-agent/start" {
			t.Errorf("expected /api/agent/test-agent/start, got %s", r.URL.Path)
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
	}))
	defer server.Close()

	client := NewClient(server.URL, "test-key", 30*time.Second)
	err := client.StartAgent("test-agent")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestGetAgent(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("expected GET, got %s", r.Method)
		}
		if r.URL.Path != "/api/agent/test-agent" {
			t.Errorf("expected /api/agent/test-agent, got %s", r.URL.Path)
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(AgentInfo{Active: true})
	}))
	defer server.Close()

	client := NewClient(server.URL, "test-key", 30*time.Second)
	info, err := client.GetAgent("test-agent")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !info.Active {
		t.Errorf("expected active to be true")
	}
}

func TestGetAgentStatus(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("expected GET, got %s", r.Method)
		}
		if r.URL.Path != "/api/agent/test-agent/status" {
			t.Errorf("expected /api/agent/test-agent/status, got %s", r.URL.Path)
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(AgentStatusHistory{
			Name:    "test-agent",
			History: []string{"status1", "status2"},
		})
	}))
	defer server.Close()

	client := NewClient(server.URL, "test-key", 30*time.Second)
	status, err := client.GetAgentStatus("test-agent")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if status.Name != "test-agent" {
		t.Errorf("expected name test-agent, got %s", status.Name)
	}
	if len(status.History) != 2 {
		t.Errorf("expected 2 history entries, got %d", len(status.History))
	}
}

func TestGetAgentObservables(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("expected GET, got %s", r.Method)
		}
		if r.URL.Path != "/api/agent/test-agent/observables" {
			t.Errorf("expected /api/agent/test-agent/observables, got %s", r.URL.Path)
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(AgentObservables{
			Name: "test-agent",
			History: []Observable{
				{ID: 1, Name: "obs1"},
			},
		})
	}))
	defer server.Close()

	client := NewClient(server.URL, "test-key", 30*time.Second)
	observables, err := client.GetAgentObservables("test-agent")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if observables.Name != "test-agent" {
		t.Errorf("expected name test-agent, got %s", observables.Name)
	}
	if len(observables.History) != 1 {
		t.Errorf("expected 1 observable, got %d", len(observables.History))
	}
}

func TestClearAgentObservables(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete {
			t.Errorf("expected DELETE, got %s", r.Method)
		}
		if r.URL.Path != "/api/agent/test-agent/observables" {
			t.Errorf("expected /api/agent/test-agent/observables, got %s", r.URL.Path)
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"Name":    "test-agent",
			"cleared": true,
		})
	}))
	defer server.Close()

	client := NewClient(server.URL, "test-key", 30*time.Second)
	err := client.ClearAgentObservables("test-agent")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestGetAgentConfigMeta(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("expected GET, got %s", r.Method)
		}
		if r.URL.Path != "/api/agent/config/metadata" {
			t.Errorf("expected /api/agent/config/metadata, got %s", r.URL.Path)
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(AgentConfigMeta{
			Filters: []string{"filter1"},
			Fields:  []string{"field1"},
		})
	}))
	defer server.Close()

	client := NewClient(server.URL, "test-key", 30*time.Second)
	meta, err := client.GetAgentConfigMeta()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if meta.Filters == nil {
		t.Errorf("expected filters to be set")
	}
}

func TestExportAgent(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("expected GET, got %s", r.Method)
		}
		if r.URL.Path != "/settings/export/test-agent" {
			t.Errorf("expected /settings/export/test-agent, got %s", r.URL.Path)
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(AgentConfig{Name: "test-agent"})
	}))
	defer server.Close()

	client := NewClient(server.URL, "test-key", 30*time.Second)
	config, err := client.ExportAgent("test-agent")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if config.Name != "test-agent" {
		t.Errorf("expected name test-agent, got %s", config.Name)
	}
}

func TestImportAgent(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("expected POST, got %s", r.Method)
		}
		if r.URL.Path != "/settings/import" {
			t.Errorf("expected /settings/import, got %s", r.URL.Path)
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
	}))
	defer server.Close()

	client := NewClient(server.URL, "test-key", 30*time.Second)
	err := client.ImportAgent(&AgentConfig{Name: "imported-agent"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestGenerateGroupProfiles(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("expected POST, got %s", r.Method)
		}
		if r.URL.Path != "/api/agent/group/generateProfiles" {
			t.Errorf("expected /api/agent/group/generateProfiles, got %s", r.URL.Path)
		}

		var body map[string]string
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("failed to decode request body: %v", err)
		}
		if body["description"] != "test description" {
			t.Errorf("expected description 'test description', got %s", body["description"])
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode([]AgentRole{
			{Name: "role1", Description: "desc1", SystemPrompt: "prompt1"},
		})
	}))
	defer server.Close()

	client := NewClient(server.URL, "test-key", 30*time.Second)
	roles, err := client.GenerateGroupProfiles("test description")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(roles) != 1 {
		t.Errorf("expected 1 role, got %d", len(roles))
	}
	if roles[0].Name != "role1" {
		t.Errorf("expected role name role1, got %s", roles[0].Name)
	}
}

func TestCreateGroup(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("expected POST, got %s", r.Method)
		}
		if r.URL.Path != "/api/agent/group/create" {
			t.Errorf("expected /api/agent/group/create, got %s", r.URL.Path)
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
	}))
	defer server.Close()

	client := NewClient(server.URL, "test-key", 30*time.Second)
	err := client.CreateGroup(
		[]AgentRole{{Name: "role1"}},
		&AgentConfig{Name: "group-agent"},
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestErrorResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		w.Write([]byte("agent not found"))
	}))
	defer server.Close()

	client := NewClient(server.URL, "test-key", 30*time.Second)
	_, err := client.GetAgent("nonexistent")
	if err == nil {
		t.Fatalf("expected error, got nil")
	}
	if err.Error() != "api error (status 404): agent not found" {
		t.Errorf("unexpected error message: %v", err)
	}
}

func TestAuthorizationHeader(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		if auth != "Bearer test-api-key" {
			t.Errorf("expected Authorization: Bearer test-api-key, got %s", auth)
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"agents": []string{},
		})
	}))
	defer server.Close()

	client := NewClient(server.URL, "test-api-key", 30*time.Second)
	_, err := client.ListAgents()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}
