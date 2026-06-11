package localagi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestListActions(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("expected GET, got %s", r.Method)
		}
		if r.URL.Path != "/api/actions" {
			t.Errorf("expected /api/actions, got %s", r.URL.Path)
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode([]string{"action1", "action2", "action3"})
	}))
	defer server.Close()

	client := NewClient(server.URL, "test-key", 30*time.Second)
	actions, err := client.ListActions()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(actions) != 3 {
		t.Errorf("expected 3 actions, got %d", len(actions))
	}
	if actions[0] != "action1" {
		t.Errorf("expected first action to be action1, got %s", actions[0])
	}
}

func TestGetActionDefinition(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("expected POST, got %s", r.Method)
		}
		if r.URL.Path != "/api/action/test-action/definition" {
			t.Errorf("expected /api/action/test-action/definition, got %s", r.URL.Path)
		}

		var body map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("failed to decode request body: %v", err)
		}
		if body["config"] == nil {
			t.Errorf("expected config in request body")
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(ActionDefinition{
			Name:        "test-action",
			Description: "Test action",
			Required:    []string{"param1"},
		})
	}))
	defer server.Close()

	client := NewClient(server.URL, "test-key", 30*time.Second)
	definition, err := client.GetActionDefinition("test-action", map[string]string{"key": "value"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if definition.Name != "test-action" {
		t.Errorf("expected name test-action, got %s", definition.Name)
	}
	if len(definition.Required) != 1 {
		t.Errorf("expected 1 required field, got %d", len(definition.Required))
	}
}

func TestGetActionDefinitionWithURLEscaping(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/action/test/action/definition" {
			t.Errorf("expected decoded path /api/action/test/action/definition, got %s", r.URL.Path)
		}
		if r.URL.RawPath != "/api/action/test%2Faction/definition" {
			t.Errorf("expected raw path /api/action/test%%2Faction/definition, got %s", r.URL.RawPath)
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(ActionDefinition{Name: "test/action"})
	}))
	defer server.Close()

	client := NewClient(server.URL, "test-key", 30*time.Second)
	_, err := client.GetActionDefinition("test/action", nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestRunAction(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("expected POST, got %s", r.Method)
		}
		if r.URL.Path != "/api/action/test-action/run" {
			t.Errorf("expected /api/action/test-action/run, got %s", r.URL.Path)
		}

		var body map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("failed to decode request body: %v", err)
		}
		if body["config"] == nil {
			t.Errorf("expected config in request body")
		}
		if body["params"] == nil {
			t.Errorf("expected params in request body")
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(ActionResult{
			Result: "success",
			Metadata: map[string]interface{}{
				"key": "value",
			},
		})
	}))
	defer server.Close()

	client := NewClient(server.URL, "test-key", 30*time.Second)
	result, err := client.RunAction(
		"test-action",
		map[string]string{"config_key": "config_value"},
		map[string]interface{}{"param1": "value1"},
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if result.Result != "success" {
		t.Errorf("expected result 'success', got %s", result.Result)
	}
	if result.Metadata["key"] != "value" {
		t.Errorf("expected metadata key=value, got %v", result.Metadata["key"])
	}
}

func TestRunActionWithURLEscaping(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/action/test/action/run" {
			t.Errorf("expected decoded path /api/action/test/action/run, got %s", r.URL.Path)
		}
		if r.URL.RawPath != "/api/action/test%2Faction/run" {
			t.Errorf("expected raw path /api/action/test%%2Faction/run, got %s", r.URL.RawPath)
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(ActionResult{Result: "ok"})
	}))
	defer server.Close()

	client := NewClient(server.URL, "test-key", 30*time.Second)
	_, err := client.RunAction("test/action", nil, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestListActionsError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte("server error"))
	}))
	defer server.Close()

	client := NewClient(server.URL, "test-key", 30*time.Second)
	_, err := client.ListActions()
	if err == nil {
		t.Fatalf("expected error, got nil")
	}
}

func TestGetActionDefinitionError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		w.Write([]byte("action not found"))
	}))
	defer server.Close()

	client := NewClient(server.URL, "test-key", 30*time.Second)
	_, err := client.GetActionDefinition("nonexistent", nil)
	if err == nil {
		t.Fatalf("expected error, got nil")
	}
}
