package sse

import (
	"bufio"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/valyala/fasthttp"
)

type (
	// Listener defines the interface for the receiving end.
	Listener interface {
		ID() string
		Chan() chan Envelope
	}

	// Envelope defines the interface for content that can be broadcast to clients.
	Envelope interface {
		String() string // Represent the envelope contents as a string for transmission.
	}

	// Manager defines the interface for managing clients and broadcasting messages.
	Manager interface {
		Send(message Envelope)
		Handle(ctx *fiber.Ctx, cl Listener)
		Register(cl Listener)
		Unregister(id string)
		Clients() []string
	}
)

type Client struct {
	id string
	ch chan Envelope
}

func NewClient(id string) Listener {
	return &Client{
		id: id,
		ch: make(chan Envelope, 50),
	}
}

func (c *Client) ID() string          { return c.id }
func (c *Client) Chan() chan Envelope { return c.ch }

// Message represents a simple message implementation.
type Message struct {
	Event string
	Time  time.Time
	Data  string
}

// NewMessage returns a new message instance.
func NewMessage(data string) *Message {
	return &Message{
		Data: data,
		Time: time.Now(),
	}
}

// String returns the message as a string (without id: line; the wrapper adds that).
func (m *Message) String() string {
	sb := strings.Builder{}

	if m.Event != "" {
		sb.WriteString(fmt.Sprintf("event: %s\n", m.Event))
	}
	sb.WriteString(fmt.Sprintf("data: %v\n\n", m.Data))

	return sb.String()
}

// WithEvent sets the event name for the message.
func (m *Message) WithEvent(event string) Envelope {
	m.Event = event
	return m
}

// ---------------------------------------------------------------------------
// identifiedEnvelope wraps an Envelope and prepends an SSE id: field.
// ---------------------------------------------------------------------------

type identifiedEnvelope struct {
	id       uint64
	inner    Envelope
}

func (ie *identifiedEnvelope) String() string {
	return fmt.Sprintf("id: %d\n%s", ie.id, ie.inner.String())
}

// EventID returns the sequence number assigned to this envelope.
func (ie *identifiedEnvelope) EventID() uint64 { return ie.id }

// ---------------------------------------------------------------------------
// eventLog – thread-safe ring buffer that stores identified events.
// ---------------------------------------------------------------------------

type logEntry struct {
	id       uint64
	envelope Envelope
}

type eventLog struct {
	mu      sync.RWMutex
	entries []logEntry
	head    int // next write position
	count   int // total entries currently stored (≤ maxSize)
	maxSize int
}

func newEventLog(maxSize int) *eventLog {
	return &eventLog{
		entries: make([]logEntry, maxSize),
		maxSize: maxSize,
	}
}

// Add stores an identified envelope in the ring buffer.
func (el *eventLog) Add(env Envelope, id uint64) {
	el.mu.Lock()
	defer el.mu.Unlock()

	el.entries[el.head] = logEntry{id: id, envelope: env}
	el.head = (el.head + 1) % el.maxSize
	if el.count < el.maxSize {
		el.count++
	}
}

// Since returns all stored events whose ID is strictly greater than sinceID,
// ordered by ascending ID. This is the core reconnection primitive.
func (el *eventLog) Since(sinceID uint64) []Envelope {
	el.mu.RLock()
	defer el.mu.RUnlock()

	result := make([]Envelope, 0, el.count)

	// Determine the starting index of the oldest entry in the ring.
	start := 0
	if el.count == el.maxSize {
		start = el.head // oldest entry is at head when ring is full
	}

	for i := 0; i < el.count; i++ {
		idx := (start + i) % el.maxSize
		entry := el.entries[idx]
		if entry.id > sinceID {
			result = append(result, entry.envelope)
		}
	}
	return result
}

// All returns every stored event in ascending ID order.
func (el *eventLog) All() []Envelope {
	return el.Since(0)
}

// ---------------------------------------------------------------------------
// broadcastManager
// ---------------------------------------------------------------------------

const (
	defaultEventLogSize = 256
	heartbeatInterval   = 15 * time.Second
)

// broadcastManager manages the clients and broadcasts messages to them.
type broadcastManager struct {
	clients        sync.Map
	broadcast      chan Envelope
	workerPoolSize int
	log            *eventLog
	nextID         atomic.Uint64
}

// NewManager initializes and returns a new Manager instance.
func NewManager(workerPoolSize int) Manager {
	manager := &broadcastManager{
		broadcast:      make(chan Envelope),
		workerPoolSize: workerPoolSize,
		log:            newEventLog(defaultEventLogSize),
	}

	manager.startWorkers()

	return manager
}

// Send assigns a stable event ID, stores the event in the log, and
// broadcasts it to all connected clients.
func (manager *broadcastManager) Send(message Envelope) {
	id := manager.nextID.Add(1)
	wrapped := &identifiedEnvelope{id: id, inner: message}
	manager.log.Add(wrapped, id)
	manager.broadcast <- wrapped
}

// Register adds a client to the broadcast list and sends full history.
func (manager *broadcastManager) Register(cl Listener) {
	manager.register(cl)
	for _, env := range manager.log.All() {
		select {
		case cl.Chan() <- env:
		default:
			// slow client – drop oldest replayed events
		}
	}
}

// Unregister removes a client from the broadcast list.
func (manager *broadcastManager) Unregister(id string) {
	manager.unregister(id)
}

// Handle sets up a new client, replays missed events, and streams new ones
// with periodic heartbeats.
//
// Reconnecting clients may supply the last received event ID via the standard
// Last-Event-ID header or via a ?since= query parameter. Events after that ID
// are replayed before live streaming begins.
func (manager *broadcastManager) Handle(c *fiber.Ctx, cl Listener) {

	manager.register(cl)
	ctx := c.Context()

	ctx.SetContentType("text/event-stream")
	ctx.Response.Header.Set("Cache-Control", "no-cache")
	ctx.Response.Header.Set("Connection", "keep-alive")
	ctx.Response.Header.Set("Access-Control-Allow-Origin", "*")
	ctx.Response.Header.Set("Access-Control-Allow-Headers", "Cache-Control")
	ctx.Response.Header.Set("Access-Control-Allow-Credentials", "true")

	// Determine the resume point from Last-Event-ID header or ?since= param.
	sinceStr := c.Get("Last-Event-ID")
	if sinceStr == "" {
		sinceStr = c.Query("since")
	}
	sinceID, _ := strconv.ParseUint(sinceStr, 10, 64)

	// Replay missed events (or full history for fresh connections).
	var replay []Envelope
	if sinceID > 0 {
		replay = manager.log.Since(sinceID)
	} else {
		replay = manager.log.All()
	}
	for _, env := range replay {
		select {
		case cl.Chan() <- env:
		default:
		}
	}

	ctx.SetBodyStreamWriter(fasthttp.StreamWriter(func(w *bufio.Writer) {
		// Tell the browser to reconnect after 3 s on disconnect.
		fmt.Fprint(w, "retry: 3000\n\n")
		w.Flush()

		ticker := time.NewTicker(heartbeatInterval)
		defer ticker.Stop()

		for {
			select {
			case msg, ok := <-cl.Chan():
				if !ok {
					return
				}
				_, err := fmt.Fprint(w, msg.String())
				if err != nil {
					return
				}
				w.Flush()

			case <-ticker.C:
				// SSE comment line – keeps the connection alive through
				// proxies but is NOT stored in the event log.
				_, err := fmt.Fprint(w, ": heartbeat\n\n")
				if err != nil {
					return
				}
				w.Flush()

			case <-ctx.Done():
				manager.unregister(cl.ID())
				close(cl.Chan())
				return
			}
		}
	}))
}

// Clients method to list connected client IDs
func (manager *broadcastManager) Clients() []string {
	var clients []string
	manager.clients.Range(func(key, value any) bool {
		id, ok := key.(string)
		if ok {
			clients = append(clients, id)
		}
		return true
	})
	return clients
}

// startWorkers starts worker goroutines for message broadcasting.
func (manager *broadcastManager) startWorkers() {
	for i := 0; i < manager.workerPoolSize; i++ {
		go func() {
			for message := range manager.broadcast {
				manager.clients.Range(func(key, value any) bool {
					client, ok := value.(Listener)
					if !ok {
						return true
					}
					select {
					case client.Chan() <- message:
					default:
						// slow client – drop the message
					}
					return true
				})
			}
		}()
	}
}

// register adds a client to the manager.
func (manager *broadcastManager) register(client Listener) {
	manager.clients.Store(client.ID(), client)
}

// unregister removes a client from the manager.
func (manager *broadcastManager) unregister(clientID string) {
	manager.clients.Delete(clientID)
}
