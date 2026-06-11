package sse

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
)

// ---------------------------------------------------------------------------
// Message serialization tests
// ---------------------------------------------------------------------------

func TestMessageString_WithID(t *testing.T) {
	msg := NewMessage("hello").WithEvent("status").(*Message)
	msg.ID = 42

	out := msg.String()

	if !strings.Contains(out, "id: 42\n") {
		t.Errorf("expected 'id: 42' in output, got: %q", out)
	}
	if !strings.Contains(out, "event: status\n") {
		t.Errorf("expected 'event: status' in output, got: %q", out)
	}
	if !strings.Contains(out, "data: hello\n\n") {
		t.Errorf("expected 'data: hello' in output, got: %q", out)
	}
}

func TestMessageString_WithoutID(t *testing.T) {
	msg := NewMessage("hello").WithEvent("status").(*Message)
	// ID remains 0 (zero value)

	out := msg.String()

	if strings.Contains(out, "id:") {
		t.Errorf("expected no 'id:' line when ID is 0, got: %q", out)
	}
	if !strings.Contains(out, "event: status\n") {
		t.Errorf("expected 'event: status' in output, got: %q", out)
	}
}

func TestMessageString_NoEvent(t *testing.T) {
	msg := NewMessage("raw data")
	msg.ID = 7

	out := msg.String()

	if !strings.Contains(out, "id: 7\n") {
		t.Errorf("expected 'id: 7' in output, got: %q", out)
	}
	if strings.Contains(out, "event:") {
		t.Errorf("expected no 'event:' line, got: %q", out)
	}
}

// ---------------------------------------------------------------------------
// History unit tests
// ---------------------------------------------------------------------------

func TestHistory_Add_AssignsIncrementingIDs(t *testing.T) {
	mgr := NewManager(1)
	client := NewClient("test")
	mgr.Register(client)

	// Send 5 messages and collect them
	for i := 0; i < 5; i++ {
		mgr.Send(NewMessage("msg"))
	}

	// Allow workers to process
	time.Sleep(50 * time.Millisecond)

	// Drain channel
	var ids []uint64
	for {
		select {
		case env := <-client.Chan():
			if id, ok := env.(Identifiable); ok {
				ids = append(ids, id.GetID())
			}
		default:
			goto done
		}
	}
done:

	if len(ids) < 5 {
		t.Fatalf("expected at least 5 messages, got %d", len(ids))
	}

	// Check monotonically increasing
	for i := 1; i < len(ids); i++ {
		if ids[i] <= ids[i-1] {
			t.Errorf("IDs not monotonically increasing: %v", ids)
			break
		}
	}
}

func TestHistory_SendSince(t *testing.T) {
	h := newHistory(100)

	// Add 20 messages with IDs 1..20
	for i := uint64(1); i <= 20; i++ {
		msg := NewMessage("data")
		msg.SetID(i)
		h.Add(msg)
	}

	// Create a client and send since ID 15
	client := NewClient("test")
	h.SendSince(client, 15)

	// Should receive exactly messages 16..20
	var received []uint64
	for {
		select {
		case env := <-client.Chan():
			if id, ok := env.(Identifiable); ok {
				received = append(received, id.GetID())
			}
		default:
			goto done
		}
	}
done:

	if len(received) != 5 {
		t.Fatalf("expected 5 messages (16-20), got %d: %v", len(received), received)
	}
	for i, id := range received {
		expected := uint64(16 + i)
		if id != expected {
			t.Errorf("expected ID %d at position %d, got %d", expected, i, id)
		}
	}
}

func TestHistory_SendSince_BoundaryEvicted(t *testing.T) {
	h := newHistory(10) // small buffer

	// Add 20 messages — first 10 will be evicted
	for i := uint64(1); i <= 20; i++ {
		msg := NewMessage("data")
		msg.SetID(i)
		h.Add(msg)
	}

	// Request since ID 5 — but messages 1-10 are evicted.
	// Should get all available messages (11-20) since they're all > 5.
	client := NewClient("test")
	h.SendSince(client, 5)

	var received []uint64
	for {
		select {
		case env := <-client.Chan():
			if id, ok := env.(Identifiable); ok {
				received = append(received, id.GetID())
			}
		default:
			goto done
		}
	}
done:

	// All 10 remaining messages (11-20) should be sent since they're all > 5
	if len(received) != 10 {
		t.Fatalf("expected 10 messages (11-20), got %d: %v", len(received), received)
	}
	if received[0] != 11 {
		t.Errorf("expected first ID to be 11, got %d", received[0])
	}
}

func TestHistory_SendSince_FutureID(t *testing.T) {
	h := newHistory(100)

	for i := uint64(1); i <= 10; i++ {
		msg := NewMessage("data")
		msg.SetID(i)
		h.Add(msg)
	}

	// Request since ID 999 — beyond any existing event
	client := NewClient("test")
	h.SendSince(client, 999)

	// Should receive nothing
	select {
	case env := <-client.Chan():
		t.Errorf("expected no messages, got: %v", env)
	default:
		// OK
	}
}

func TestHistory_SendSince_SkipsNonIdentifiable(t *testing.T) {
	h := newHistory(100)

	// Add a non-identifiable envelope
	h.Add(&plainEnvelope{data: "no-id"})

	// Add an identifiable one
	msg := NewMessage("with-id")
	msg.SetID(1)
	h.Add(msg)

	client := NewClient("test")
	h.SendSince(client, 0)

	// Should only receive the identifiable message
	var count int
	for {
		select {
		case <-client.Chan():
			count++
		default:
			goto done
		}
	}
done:
	if count != 1 {
		t.Errorf("expected 1 message (identifiable only), got %d", count)
	}
}

// plainEnvelope is a non-Identifiable Envelope for testing.
type plainEnvelope struct {
	data string
}

func (p *plainEnvelope) String() string { return "data: " + p.data + "\n\n" }

// ---------------------------------------------------------------------------
// Slow client protection
// ---------------------------------------------------------------------------

func TestHistory_Send_SlowClient(t *testing.T) {
	h := newHistory(100)

	// Add more messages than the client channel can hold (cap=50)
	for i := uint64(1); i <= 80; i++ {
		msg := NewMessage("data")
		msg.SetID(i)
		h.Add(msg)
	}

	// Client with default channel buffer of 50
	client := NewClient("slow")

	// This should NOT block even though history has 80 messages and channel cap is 50
	done := make(chan struct{})
	go func() {
		h.Send(client)
		close(done)
	}()

	select {
	case <-done:
		// OK — Send returned without blocking
	case <-time.After(2 * time.Second):
		t.Fatal("Send blocked on slow client")
	}

	// Drain and verify we got at most 50 (channel buffer size)
	var count int
	for {
		select {
		case <-client.Chan():
			count++
		default:
			goto finished
		}
	}
finished:
	if count > 50 {
		t.Errorf("expected at most 50 messages in channel, got %d", count)
	}
}

// ---------------------------------------------------------------------------
// Heartbeat tests
// ---------------------------------------------------------------------------

func TestHeartbeat_NotInHistory(t *testing.T) {
	// Heartbeats are SSE comments written directly to the stream,
	// never passed through the broadcast channel or history.
	// We verify this by checking that after sending regular messages,
	// history contains only those messages and no heartbeat envelopes.

	mgr := NewManagerWithConfig(1, 100, 50*time.Millisecond)
	client := NewClient("hb-test")
	mgr.Register(client)

	// Send a few real messages
	for i := 0; i < 3; i++ {
		mgr.Send(NewMessage("real"))
	}

	// Wait for workers to process + some heartbeats to fire
	time.Sleep(200 * time.Millisecond)

	// Check the manager's history — should only contain "real" messages
	bm := mgr.(*broadcastManager)
	bm.messageHistory.mu.RLock()
	histLen := len(bm.messageHistory.messages)
	bm.messageHistory.mu.RUnlock()

	if histLen != 3 {
		t.Errorf("expected 3 messages in history, got %d (heartbeats may have leaked)", histLen)
	}
}

// ---------------------------------------------------------------------------
// Manager integration tests
// ---------------------------------------------------------------------------

func TestManager_Send_AssignsIDs(t *testing.T) {
	mgr := NewManager(1)
	client := NewClient("test")
	mgr.Register(client)

	mgr.Send(NewMessage("a"))
	mgr.Send(NewMessage("b"))
	mgr.Send(NewMessage("c"))

	time.Sleep(50 * time.Millisecond)

	var ids []uint64
	for {
		select {
		case env := <-client.Chan():
			if id, ok := env.(Identifiable); ok {
				ids = append(ids, id.GetID())
			}
		default:
			goto done
		}
	}
done:

	if len(ids) != 3 {
		t.Fatalf("expected 3 messages, got %d", len(ids))
	}
	if ids[0] != 1 || ids[1] != 2 || ids[2] != 3 {
		t.Errorf("expected IDs [1,2,3], got %v", ids)
	}
}

func TestManager_LastEventID(t *testing.T) {
	mgr := NewManager(1)
	client := NewClient("test")
	mgr.Register(client)

	if mgr.LastEventID() != 0 {
		t.Errorf("expected LastEventID 0, got %d", mgr.LastEventID())
	}

	mgr.Send(NewMessage("x"))
	mgr.Send(NewMessage("y"))

	time.Sleep(50 * time.Millisecond)

	if mgr.LastEventID() != 2 {
		t.Errorf("expected LastEventID 2, got %d", mgr.LastEventID())
	}
}

// ---------------------------------------------------------------------------
// Integration helpers
// ---------------------------------------------------------------------------

// startSSEServer starts a Fiber app with the given handler on a random port.
// Returns the base URL and a shutdown function.
func startSSEServer(t *testing.T, handler fiber.Handler) (baseURL string, shutdown func()) {
	t.Helper()
	app := fiber.New()
	app.Get("/sse", handler)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("failed to listen: %v", err)
	}

	go app.Listener(ln)

	baseURL = fmt.Sprintf("http://%s", ln.Addr().String())
	shutdown = func() {
		app.Shutdown()
	}
	return
}

// readSSEEvents connects to the given URL and reads SSE events until timeout.
// Returns the list of event IDs seen and whether a heartbeat was observed.
func readSSEEvents(t *testing.T, url string, timeout time.Duration) (eventIDs []string, gotHeartbeat bool) {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		t.Fatalf("failed to create request: %v", err)
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		// Context timeout is expected — we still process what we got
		return eventIDs, gotHeartbeat
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}

	reader := bufio.NewReader(resp.Body)
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			return eventIDs, gotHeartbeat
		}
		line = strings.TrimRight(line, "\r\n")
		if strings.HasPrefix(line, "id: ") {
			eventIDs = append(eventIDs, strings.TrimPrefix(line, "id: "))
		}
		if line == ": heartbeat" {
			gotHeartbeat = true
		}
	}
}

// ---------------------------------------------------------------------------
// Integration: SSE Handle with since parameter
// ---------------------------------------------------------------------------

func TestHandle_SinceParam(t *testing.T) {
	mgr := NewManagerWithConfig(1, 100, 100*time.Millisecond)
	client1 := NewClient("producer")
	mgr.Register(client1)

	// Send 10 messages so they get IDs 1..10
	for i := 0; i < 10; i++ {
		mgr.Send(NewMessage("event-data"))
	}
	time.Sleep(100 * time.Millisecond)

	if mgr.LastEventID() != 10 {
		t.Fatalf("expected last ID 10, got %d", mgr.LastEventID())
	}

	baseURL, shutdown := startSSEServer(t, func(c *fiber.Ctx) error {
		cl := NewClient("reconnect")
		mgr.Handle(c, cl)
		return nil
	})
	defer shutdown()

	// Reconnect with since=7 → should get IDs 8, 9, 10
	eventIDs, gotHeartbeat := readSSEEvents(t, baseURL+"/sse?since=7", 1*time.Second)

	if len(eventIDs) < 3 {
		t.Errorf("expected at least 3 event IDs (8,9,10), got %d: %v", len(eventIDs), eventIDs)
	} else {
		expected := []string{"8", "9", "10"}
		for i, exp := range expected {
			if eventIDs[i] != exp {
				t.Errorf("event ID at position %d: expected %s, got %s", i, exp, eventIDs[i])
			}
		}
	}

	if !gotHeartbeat {
		t.Log("warning: heartbeat not observed within timeout (timing-dependent)")
	}
}

func TestHandle_NoSince_FullHistory(t *testing.T) {
	mgr := NewManagerWithConfig(1, 100, time.Hour) // no heartbeat interference
	client := NewClient("producer")
	mgr.Register(client)

	for i := 0; i < 5; i++ {
		mgr.Send(NewMessage("data"))
	}
	time.Sleep(100 * time.Millisecond)

	baseURL, shutdown := startSSEServer(t, func(c *fiber.Ctx) error {
		cl := NewClient("full-hist")
		mgr.Handle(c, cl)
		return nil
	})
	defer shutdown()

	eventIDs, _ := readSSEEvents(t, baseURL+"/sse", 1*time.Second)

	if len(eventIDs) != 5 {
		t.Errorf("expected 5 event IDs from full history, got %d: %v", len(eventIDs), eventIDs)
	}
}

func TestHandle_InvalidSince_FullHistory(t *testing.T) {
	mgr := NewManagerWithConfig(1, 100, time.Hour)
	client := NewClient("producer")
	mgr.Register(client)

	for i := 0; i < 3; i++ {
		mgr.Send(NewMessage("data"))
	}
	time.Sleep(100 * time.Millisecond)

	baseURL, shutdown := startSSEServer(t, func(c *fiber.Ctx) error {
		cl := NewClient("bad-since")
		mgr.Handle(c, cl)
		return nil
	})
	defer shutdown()

	// Invalid since value should be treated as 0 (full history)
	eventIDs, _ := readSSEEvents(t, baseURL+"/sse?since=notanumber", 1*time.Second)

	if len(eventIDs) != 3 {
		t.Errorf("expected 3 event IDs from full history, got %d: %v", len(eventIDs), eventIDs)
	}
}

// ---------------------------------------------------------------------------
// Reconnection scenario: disconnect + since resume
// ---------------------------------------------------------------------------

func TestReconnect_ResumeFromBreakpoint(t *testing.T) {
	mgr := NewManagerWithConfig(1, 100, time.Hour) // no heartbeat interference

	baseURL, shutdown := startSSEServer(t, func(c *fiber.Ctx) error {
		cl := NewClient("client-" + c.Query("id", "default"))
		mgr.Handle(c, cl)
		return nil
	})
	defer shutdown()

	// Phase 1: Send first batch of events
	for i := 0; i < 5; i++ {
		mgr.Send(NewMessage("batch1"))
	}
	time.Sleep(100 * time.Millisecond)

	// Connect and read first batch (full history, no since)
	firstBatchIDs, _ := readSSEEvents(t, baseURL+"/sse?id=first", 1*time.Second)

	if len(firstBatchIDs) != 5 {
		t.Fatalf("first connection: expected 5 IDs, got %d: %v", len(firstBatchIDs), firstBatchIDs)
	}

	// Record the last ID the client saw before "disconnecting"
	lastSeenID := firstBatchIDs[len(firstBatchIDs)-1]

	// Phase 2: While disconnected, more events arrive
	for i := 0; i < 5; i++ {
		mgr.Send(NewMessage("batch2"))
	}
	time.Sleep(100 * time.Millisecond)

	// Phase 3: Reconnect with since=<lastSeenID>
	resumedIDs, _ := readSSEEvents(t, baseURL+"/sse?id=second&since="+lastSeenID, 1*time.Second)

	// Should receive only the 5 new events (IDs 6-10), not the first 5
	if len(resumedIDs) != 5 {
		t.Fatalf("reconnect: expected 5 IDs (6-10), got %d: %v", len(resumedIDs), resumedIDs)
	}

	// Verify no overlap with first batch
	firstSet := make(map[string]bool)
	for _, id := range firstBatchIDs {
		firstSet[id] = true
	}
	for _, id := range resumedIDs {
		if firstSet[id] {
			t.Errorf("reconnect received duplicate ID %s that was already seen", id)
		}
	}

	// Verify the resumed IDs are 6,7,8,9,10
	expected := []string{"6", "7", "8", "9", "10"}
	for i, exp := range expected {
		if i < len(resumedIDs) && resumedIDs[i] != exp {
			t.Errorf("resumed ID at position %d: expected %s, got %s", i, exp, resumedIDs[i])
		}
	}
}

// ---------------------------------------------------------------------------
// Concurrent safety
// ---------------------------------------------------------------------------

func TestConcurrent_SendAndHistory(t *testing.T) {
	mgr := NewManager(3)
	client := NewClient("concurrent")
	mgr.Register(client)

	var wg sync.WaitGroup

	// Multiple goroutines sending concurrently
	for g := 0; g < 5; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 20; i++ {
				mgr.Send(NewMessage("concurrent"))
			}
		}()
	}

	// Simultaneously read history
	wg.Add(1)
	go func() {
		defer wg.Done()
		time.Sleep(50 * time.Millisecond)
		bm := mgr.(*broadcastManager)
		bm.messageHistory.mu.RLock()
		_ = len(bm.messageHistory.messages)
		bm.messageHistory.mu.RUnlock()
	}()

	wg.Wait()
	time.Sleep(200 * time.Millisecond)

	// Verify we got 100 events total with unique IDs
	bm := mgr.(*broadcastManager)
	bm.messageHistory.mu.RLock()
	histLen := len(bm.messageHistory.messages)
	// Check all IDs are unique
	idSet := make(map[uint64]bool)
	for _, msg := range bm.messageHistory.messages {
		if id, ok := msg.(Identifiable); ok {
			if idSet[id.GetID()] {
				t.Errorf("duplicate ID %d in history", id.GetID())
			}
			idSet[id.GetID()] = true
		}
	}
	bm.messageHistory.mu.RUnlock()

	if histLen != 100 {
		t.Errorf("expected 100 messages in history, got %d", histLen)
	}
}
