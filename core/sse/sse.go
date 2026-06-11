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

	// Identifiable is an optional interface for Envelope implementations that
	// carry a stable event ID. The broadcastManager assigns IDs automatically.
	Identifiable interface {
		GetID() uint64
		SetID(id uint64)
	}

	// Manager defines the interface for managing clients and broadcasting messages.
	Manager interface {
		Send(message Envelope)
		Handle(ctx *fiber.Ctx, cl Listener)
		Register(cl Listener)
		Unregister(id string)
		Clients() []string
		LastEventID() uint64
	}

	History interface {
		Add(message Envelope) // Add adds a message to the history.
		Send(c Listener)      // Send sends the history to a client.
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
	ID    uint64
}

// NewMessage returns a new message instance.
func NewMessage(data string) *Message {
	return &Message{
		Data: data,
		Time: time.Now(),
	}
}

// String returns the message as a string in SSE wire format.
func (m *Message) String() string {
	sb := strings.Builder{}

	if m.ID > 0 {
		sb.WriteString(fmt.Sprintf("id: %d\n", m.ID))
	}
	if m.Event != "" {
		sb.WriteString(fmt.Sprintf("event: %s\n", m.Event))
	}
	sb.WriteString(fmt.Sprintf("data: %v\n\n", m.Data))

	return sb.String()
}

// GetID returns the message ID. Part of the Identifiable interface used by history.
func (m *Message) GetID() uint64 {
	return m.ID
}

// SetID assigns an ID to the message.
func (m *Message) SetID(id uint64) {
	m.ID = id
}

// WithEvent sets the event name for the message.
func (m *Message) WithEvent(event string) Envelope {
	m.Event = event
	return m
}

// broadcastManager manages the clients and broadcasts messages to them.
type broadcastManager struct {
	clients           sync.Map
	broadcast         chan Envelope
	workerPoolSize    int
	messageHistory    *history
	eventSeq          uint64 // atomic counter for stable event IDs
	heartbeatInterval time.Duration
}

// DefaultHistorySize is the maximum number of events retained in the history buffer.
const DefaultHistorySize = 500

// DefaultHeartbeatInterval is the default interval between SSE heartbeat comments.
const DefaultHeartbeatInterval = 15 * time.Second

// NewManager initializes and returns a new Manager instance.
func NewManager(workerPoolSize int) Manager {
	return NewManagerWithConfig(workerPoolSize, DefaultHistorySize, DefaultHeartbeatInterval)
}

// NewManagerWithConfig creates a Manager with configurable history size and heartbeat interval.
func NewManagerWithConfig(workerPoolSize, historySize int, heartbeatInterval time.Duration) Manager {
	manager := &broadcastManager{
		broadcast:         make(chan Envelope),
		workerPoolSize:    workerPoolSize,
		messageHistory:    newHistory(historySize),
		heartbeatInterval: heartbeatInterval,
	}

	manager.startWorkers()

	return manager
}

// Send broadcasts a message to all connected clients.
// Assigns a stable, monotonically increasing ID to identifiable messages.
func (manager *broadcastManager) Send(message Envelope) {
	if id, ok := message.(Identifiable); ok {
		id.SetID(atomic.AddUint64(&manager.eventSeq, 1))
	}
	manager.broadcast <- message
}

// LastEventID returns the most recently assigned event ID.
func (manager *broadcastManager) LastEventID() uint64 {
	return atomic.LoadUint64(&manager.eventSeq)
}

// Register adds a client to the broadcast list and sends message history.
func (manager *broadcastManager) Register(cl Listener) {
	manager.register(cl)
	manager.messageHistory.Send(cl)
}

// Unregister removes a client from the broadcast list and closes its channel.
func (manager *broadcastManager) Unregister(id string) {
	manager.unregister(id)
}

// Handle sets up a new client and handles the connection.
func (manager *broadcastManager) Handle(c *fiber.Ctx, cl Listener) {

	manager.register(cl)
	ctx := c.Context()

	ctx.SetContentType("text/event-stream")
	ctx.Response.Header.Set("Cache-Control", "no-cache")
	ctx.Response.Header.Set("Connection", "keep-alive")
	ctx.Response.Header.Set("Access-Control-Allow-Origin", "*")
	ctx.Response.Header.Set("Access-Control-Allow-Headers", "Cache-Control")
	ctx.Response.Header.Set("Access-Control-Allow-Credentials", "true")

	// Parse optional "since" query parameter for resume-from-breakpoint.
	var sinceID uint64
	if s := c.Query("since"); s != "" {
		if parsed, err := strconv.ParseUint(s, 10, 64); err == nil {
			sinceID = parsed
		}
	}

	// Send history to the newly connected client.
	// If sinceID > 0, only send events with ID > sinceID (resume mode).
	if sinceID > 0 {
		manager.messageHistory.SendSince(cl, sinceID)
	} else {
		manager.messageHistory.Send(cl)
	}

	heartbeat := manager.heartbeatInterval
	if heartbeat <= 0 {
		heartbeat = DefaultHeartbeatInterval
	}

	ctx.SetBodyStreamWriter(fasthttp.StreamWriter(func(w *bufio.Writer) {
		ticker := time.NewTicker(heartbeat)
		defer ticker.Stop()
		for {
			select {
			case msg, ok := <-cl.Chan():
				if !ok {
					// If the channel is closed, return from the function
					return
				}
				_, err := fmt.Fprint(w, msg.String())
				if err != nil {
					// If an error occurs (e.g., client has disconnected), return from the function
					return
				}

				w.Flush()

			case <-ticker.C:
				// SSE comment line as heartbeat — invisible to EventSource listeners
				// but keeps the connection alive for proxies and load balancers.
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
				// Add to history once per message, not per client.
				manager.messageHistory.Add(message)

				manager.clients.Range(func(key, value any) bool {
					client, ok := value.(Listener)
					if !ok {
						return true // Continue iteration
					}
					select {
					case client.Chan() <- message:
					default:
						// If the client's channel is full, drop the message
					}
					return true // Continue iteration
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

type history struct {
	mu       sync.RWMutex
	messages []Envelope
	maxSize  int // Maximum number of messages to retain
}

func newHistory(maxSize int) *history {
	if maxSize <= 0 {
		maxSize = DefaultHistorySize
	}
	return &history{
		messages: make([]Envelope, 0, maxSize),
		maxSize:  maxSize,
	}
}

// Add appends a message to the history, evicting the oldest when full.
func (h *history) Add(message Envelope) {
	h.mu.Lock()
	defer h.mu.Unlock()

	h.messages = append(h.messages, message)
	// Ensure history does not exceed maxSize
	if len(h.messages) > h.maxSize {
		excess := len(h.messages) - h.maxSize
		h.messages = h.messages[excess:]
	}
}

// Send replays the full history to a client (non-blocking per message).
func (h *history) Send(c Listener) {
	h.mu.RLock()
	snapshot := make([]Envelope, len(h.messages))
	copy(snapshot, h.messages)
	h.mu.RUnlock()

	for _, msg := range snapshot {
		select {
		case c.Chan() <- msg:
		default:
			// Slow client — skip to avoid blocking
		}
	}
}

// SendSince replays only events whose ID is strictly greater than sinceID.
// If sinceID points to an evicted event, all available history is sent.
func (h *history) SendSince(c Listener, sinceID uint64) {
	h.mu.RLock()
	snapshot := make([]Envelope, len(h.messages))
	copy(snapshot, h.messages)
	h.mu.RUnlock()

	for _, msg := range snapshot {
		id, ok := msg.(Identifiable)
		if !ok {
			continue // skip non-identifiable messages in since mode
		}
		if id.GetID() > sinceID {
			select {
			case c.Chan() <- msg:
			default:
				// Slow client — skip to avoid blocking
			}
		}
	}
}
