package localagi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestSendMessage(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("expected POST, got %s", r.Method)
		}
		if r.URL.Path != "/api/chat/test-agent" {
			t.Errorf("expected /api/chat/test-agent, got %s", r.URL.Path)
		}

		var msg Message
		if err := json.NewDecoder(r.Body).Decode(&msg); err != nil {
			t.Errorf("failed to decode request body: %v", err)
		}
		if msg.Message != "hello" {
			t.Errorf("expected message 'hello', got %s", msg.Message)
		}

		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	client := NewClient(server.URL, "test-key", 30*time.Second)
	err := client.SendMessage("test-agent", "hello")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestSendMessageWithURLEscaping(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/chat/test/agent" {
			t.Errorf("expected decoded path /api/chat/test/agent, got %s", r.URL.Path)
		}
		if r.URL.RawPath != "/api/chat/test%2Fagent" {
			t.Errorf("expected raw path /api/chat/test%%2Fagent, got %s", r.URL.RawPath)
		}

		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	client := NewClient(server.URL, "test-key", 30*time.Second)
	err := client.SendMessage("test/agent", "hello")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestNotify(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("expected GET, got %s", r.Method)
		}
		if r.URL.Path != "/api/notify/test-agent" {
			t.Errorf("expected /api/notify/test-agent, got %s", r.URL.Path)
		}

		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	client := NewClient(server.URL, "test-key", 30*time.Second)
	err := client.Notify("test-agent", "notification")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestNotifyWithURLEscaping(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/notify/test/agent" {
			t.Errorf("expected decoded path /api/notify/test/agent, got %s", r.URL.Path)
		}
		if r.URL.RawPath != "/api/notify/test%2Fagent" {
			t.Errorf("expected raw path /api/notify/test%%2Fagent, got %s", r.URL.RawPath)
		}

		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	client := NewClient(server.URL, "test-key", 30*time.Second)
	err := client.Notify("test/agent", "notification")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestSendMessageError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte("internal error"))
	}))
	defer server.Close()

	client := NewClient(server.URL, "test-key", 30*time.Second)
	err := client.SendMessage("test-agent", "hello")
	if err == nil {
		t.Fatalf("expected error, got nil")
	}
}
