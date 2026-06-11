package localagi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestGetAIResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("expected POST, got %s", r.Method)
		}
		if r.URL.Path != "/v1/responses" {
			t.Errorf("expected /v1/responses, got %s", r.URL.Path)
		}

		var body RequestBody
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("failed to decode request body: %v", err)
		}
		if body.Model != "test-agent" {
			t.Errorf("expected model test-agent, got %s", body.Model)
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(ResponseBody{
			Status:    "completed",
			CreatedAt: 1234567890,
			Output:    []ResponseBase{},
		})
	}))
	defer server.Close()

	client := NewClient(server.URL, "test-key", 30*time.Second)
	resp, err := client.GetAIResponse(&RequestBody{
		Model: "test-agent",
		Input: "hello",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if resp.Status != "completed" {
		t.Errorf("expected status completed, got %s", resp.Status)
	}
}

func TestGetAIResponseWithError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(ResponseBody{
			Status: "failed",
			Error:  "model error",
		})
	}))
	defer server.Close()

	client := NewClient(server.URL, "test-key", 30*time.Second)
	_, err := client.GetAIResponse(&RequestBody{
		Model: "test-agent",
		Input: "hello",
	})
	if err == nil {
		t.Fatalf("expected error, got nil")
	}
}

func TestSimpleAIResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body RequestBody
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("failed to decode request body: %v", err)
		}
		if body.Model != "test-agent" {
			t.Errorf("expected model test-agent, got %s", body.Model)
		}
		if body.Input != "hello" {
			t.Errorf("expected input 'hello', got %v", body.Input)
		}
		if body.Temperature == nil || *body.Temperature != 0.7 {
			t.Errorf("expected temperature 0.7")
		}

		// Write raw JSON to ensure ResponseBase (json.RawMessage) is properly encoded
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{
			"status": "completed",
			"created_at": 1234567890,
			"output": [
				{
					"type": "message",
					"role": "assistant",
					"status": "completed",
					"content": [
						{"type": "output_text", "text": "Hello! How can I help?"}
					]
				}
			],
			"tools": []
		}`))
	}))
	defer server.Close()

	client := NewClient(server.URL, "test-key", 30*time.Second)
	text, err := client.SimpleAIResponse("test-agent", "hello")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if text != "Hello! How can I help?" {
		t.Errorf("expected 'Hello! How can I help?', got %s", text)
	}
}

func TestChatAIResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body RequestBody
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("failed to decode request body: %v", err)
		}

		messages, ok := body.Input.([]interface{})
		if !ok {
			t.Errorf("expected input to be array, got %T", body.Input)
		}
		if len(messages) != 2 {
			t.Errorf("expected 2 messages, got %d", len(messages))
		}

		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{
			"status": "completed",
			"created_at": 1234567890,
			"output": [
				{
					"type": "message",
					"role": "assistant",
					"status": "completed",
					"content": [
						{"type": "output_text", "text": "Response to chat"}
					]
				}
			],
			"tools": []
		}`))
	}))
	defer server.Close()

	client := NewClient(server.URL, "test-key", 30*time.Second)
	text, err := client.ChatAIResponse("test-agent", []InputMessage{
		{Type: "message", Role: "user", Content: "Hello"},
		{Type: "message", Role: "user", Content: "How are you?"},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if text != "Response to chat" {
		t.Errorf("expected 'Response to chat', got %s", text)
	}
}

func TestGetAIResponseHTTPError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		w.Write([]byte("bad request"))
	}))
	defer server.Close()

	client := NewClient(server.URL, "test-key", 30*time.Second)
	_, err := client.GetAIResponse(&RequestBody{
		Model: "test-agent",
		Input: "hello",
	})
	if err == nil {
		t.Fatalf("expected error, got nil")
	}
}
