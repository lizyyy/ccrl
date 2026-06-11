package conversations

import (
	"fmt"
	"sync"
	"time"

	"github.com/mudler/xlog"
	"github.com/sashabaranov/go-openai"
)

type TrackerKey interface{ ~int | ~int64 | ~string }

// ConversationMeta holds low-sensitivity metadata about a stored conversation.
// It deliberately omits message contents.
type ConversationMeta[K TrackerKey] struct {
	Key          K         `json:"key"`
	MessageCount int       `json:"message_count"`
	CreatedAt    time.Time `json:"created_at"`
	LastAccessed time.Time `json:"last_accessed"`
	ExpiresAt    time.Time `json:"expires_at"`
}

type ConversationTracker[K TrackerKey] struct {
	convMutex           sync.Mutex
	currentconversation map[K][]openai.ChatCompletionMessage
	lastMessageTime     map[K]time.Time
	createdTime         map[K]time.Time
	lastMessageDuration time.Duration
}

func NewConversationTracker[K TrackerKey](lastMessageDuration time.Duration) *ConversationTracker[K] {
	return &ConversationTracker[K]{
		lastMessageDuration: lastMessageDuration,
		currentconversation: map[K][]openai.ChatCompletionMessage{},
		lastMessageTime:     map[K]time.Time{},
		createdTime:         map[K]time.Time{},
	}
}

func (c *ConversationTracker[K]) GetConversation(key K) []openai.ChatCompletionMessage {
	// Lock the conversation mutex to update the conversation history
	c.convMutex.Lock()
	defer c.convMutex.Unlock()

	// Clear up the conversation if the last message was sent more than lastMessageDuration ago
	currentConv := []openai.ChatCompletionMessage{}
	lastMessageTime := c.lastMessageTime[key]
	if lastMessageTime.IsZero() {
		lastMessageTime = time.Now()
	}
	if lastMessageTime.Add(c.lastMessageDuration).Before(time.Now()) {
		currentConv = []openai.ChatCompletionMessage{}
		c.lastMessageTime[key] = time.Now()
		xlog.Debug("Conversation history does not exist for", "key", fmt.Sprintf("%v", key))
	} else {
		xlog.Debug("Conversation history exists for", "key", fmt.Sprintf("%v", key))
		currentConv = append(currentConv, c.currentconversation[key]...)
	}

	// cleanup other conversations if older
	for k := range c.currentconversation {
		lastMessage, exists := c.lastMessageTime[k]
		if !exists {
			delete(c.currentconversation, k)
			delete(c.lastMessageTime, k)
			delete(c.createdTime, k)
			continue
		}
		if lastMessage.Add(c.lastMessageDuration).Before(time.Now()) {
			xlog.Debug("Cleaning up conversation for", k)
			delete(c.currentconversation, k)
			delete(c.lastMessageTime, k)
			delete(c.createdTime, k)
		}
	}

	return currentConv

}

func (c *ConversationTracker[K]) AddMessage(key K, message openai.ChatCompletionMessage) {
	// Lock the conversation mutex to update the conversation history
	c.convMutex.Lock()
	defer c.convMutex.Unlock()

	if _, exists := c.createdTime[key]; !exists {
		c.createdTime[key] = time.Now()
	}
	c.currentconversation[key] = append(c.currentconversation[key], message)
	c.lastMessageTime[key] = time.Now()
}

func (c *ConversationTracker[K]) SetConversation(key K, messages []openai.ChatCompletionMessage) {
	// Lock the conversation mutex to update the conversation history
	c.convMutex.Lock()
	defer c.convMutex.Unlock()

	if _, exists := c.createdTime[key]; !exists {
		c.createdTime[key] = time.Now()
	}
	c.currentconversation[key] = messages
	c.lastMessageTime[key] = time.Now()
}

// ListConversations returns metadata for all non-expired conversations without
// exposing message contents. Expired entries are cleaned up during the call.
func (c *ConversationTracker[K]) ListConversations() []ConversationMeta[K] {
	c.convMutex.Lock()
	defer c.convMutex.Unlock()

	now := time.Now()
	result := []ConversationMeta[K]{}

	for k, msgs := range c.currentconversation {
		lastAccess, exists := c.lastMessageTime[k]
		if !exists {
			delete(c.currentconversation, k)
			delete(c.lastMessageTime, k)
			delete(c.createdTime, k)
			continue
		}
		if lastAccess.Add(c.lastMessageDuration).Before(now) {
			delete(c.currentconversation, k)
			delete(c.lastMessageTime, k)
			delete(c.createdTime, k)
			continue
		}

		created := c.createdTime[k]
		if created.IsZero() {
			created = lastAccess
		}

		result = append(result, ConversationMeta[K]{
			Key:          k,
			MessageCount: len(msgs),
			CreatedAt:    created,
			LastAccessed: lastAccess,
			ExpiresAt:    lastAccess.Add(c.lastMessageDuration),
		})
	}

	return result
}

// DeleteConversation removes a conversation by key. Returns true if the
// conversation existed, false otherwise.
func (c *ConversationTracker[K]) DeleteConversation(key K) bool {
	c.convMutex.Lock()
	defer c.convMutex.Unlock()

	_, exists := c.currentconversation[key]
	delete(c.currentconversation, key)
	delete(c.lastMessageTime, key)
	delete(c.createdTime, key)
	return exists
}
