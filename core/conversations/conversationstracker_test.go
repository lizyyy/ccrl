package conversations_test

import (
	"fmt"
	"sync"
	"time"

	"github.com/mudler/LocalAGI/core/conversations"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/sashabaranov/go-openai"
)

var _ = Describe("ConversationTracker", func() {
	var (
		tracker  *conversations.ConversationTracker[string]
		duration time.Duration
	)

	BeforeEach(func() {
		duration = 1 * time.Second
		tracker = conversations.NewConversationTracker[string](duration)
	})

	It("should initialize with empty conversations", func() {
		Expect(tracker.GetConversation("test")).To(BeEmpty())
	})

	It("should add a message and retrieve it", func() {
		message := openai.ChatCompletionMessage{
			Role:    openai.ChatMessageRoleUser,
			Content: "Hello",
		}
		tracker.AddMessage("test", message)
		conv := tracker.GetConversation("test")
		Expect(conv).To(HaveLen(1))
		Expect(conv[0]).To(Equal(message))
	})

	It("should clear the conversation after the duration", func() {
		message := openai.ChatCompletionMessage{
			Role:    openai.ChatMessageRoleUser,
			Content: "Hello",
		}
		tracker.AddMessage("test", message)
		time.Sleep(2 * time.Second)
		conv := tracker.GetConversation("test")
		Expect(conv).To(BeEmpty())
	})

	It("should keep the conversation within the duration", func() {
		message := openai.ChatCompletionMessage{
			Role:    openai.ChatMessageRoleUser,
			Content: "Hello",
		}
		tracker.AddMessage("test", message)
		time.Sleep(500 * time.Millisecond) // Half the duration
		conv := tracker.GetConversation("test")
		Expect(conv).To(HaveLen(1))
		Expect(conv[0]).To(Equal(message))
	})

	It("should handle multiple keys and clear old conversations", func() {
		message1 := openai.ChatCompletionMessage{
			Role:    openai.ChatMessageRoleUser,
			Content: "Hello 1",
		}
		message2 := openai.ChatCompletionMessage{
			Role:    openai.ChatMessageRoleUser,
			Content: "Hello 2",
		}

		tracker.AddMessage("key1", message1)
		tracker.AddMessage("key2", message2)

		time.Sleep(2 * time.Second)

		conv1 := tracker.GetConversation("key1")
		conv2 := tracker.GetConversation("key2")

		Expect(conv1).To(BeEmpty())
		Expect(conv2).To(BeEmpty())
	})

	It("should handle different key types", func() {
		trackerInt := conversations.NewConversationTracker[int](duration)
		trackerInt64 := conversations.NewConversationTracker[int64](duration)

		message := openai.ChatCompletionMessage{
			Role:    openai.ChatMessageRoleUser,
			Content: "Hello",
		}

		trackerInt.AddMessage(1, message)
		trackerInt64.AddMessage(int64(1), message)

		Expect(trackerInt.GetConversation(1)).To(HaveLen(1))
		Expect(trackerInt64.GetConversation(int64(1))).To(HaveLen(1))
	})

	It("should cleanup other conversations if older", func() {
		message := openai.ChatCompletionMessage{
			Role:    openai.ChatMessageRoleUser,
			Content: "Hello",
		}
		tracker.AddMessage("key1", message)
		tracker.AddMessage("key2", message)
		time.Sleep(2 * time.Second)
		tracker.GetConversation("key3")
		Expect(tracker.GetConversation("key1")).To(BeEmpty())
		Expect(tracker.GetConversation("key2")).To(BeEmpty())
	})

	// --- Admin: ListConversations ---

	It("should list metadata for active conversations", func() {
		tracker.SetConversation("id1", []openai.ChatCompletionMessage{
			{Role: openai.ChatMessageRoleUser, Content: "hi"},
		})
		tracker.SetConversation("id2", []openai.ChatCompletionMessage{
			{Role: openai.ChatMessageRoleUser, Content: "a"},
			{Role: openai.ChatMessageRoleAssistant, Content: "b"},
		})

		metas := tracker.ListConversations()
		Expect(metas).To(HaveLen(2))

		byKey := map[string]conversations.ConversationMeta[string]{}
		for _, m := range metas {
			byKey[m.Key] = m
		}
		Expect(byKey["id1"].MessageCount).To(Equal(1))
		Expect(byKey["id2"].MessageCount).To(Equal(2))
		Expect(byKey["id1"].ExpiresAt).To(BeTemporally(">", byKey["id1"].LastAccessed))
	})

	It("should exclude expired conversations from list", func() {
		tracker.SetConversation("old", []openai.ChatCompletionMessage{
			{Role: openai.ChatMessageRoleUser, Content: "x"},
		})
		time.Sleep(2 * time.Second) // exceed 1s TTL

		metas := tracker.ListConversations()
		Expect(metas).To(BeEmpty())
	})

	It("should list only non-expired conversations when mixed", func() {
		tracker.SetConversation("old", []openai.ChatCompletionMessage{
			{Role: openai.ChatMessageRoleUser, Content: "x"},
		})
		time.Sleep(2 * time.Second) // "old" expires

		tracker.SetConversation("fresh", []openai.ChatCompletionMessage{
			{Role: openai.ChatMessageRoleUser, Content: "y"},
		})

		metas := tracker.ListConversations()
		Expect(metas).To(HaveLen(1))
		Expect(metas[0].Key).To(Equal("fresh"))
	})

	// --- Admin: DeleteConversation ---

	It("should delete an existing conversation and return true", func() {
		tracker.SetConversation("del-me", []openai.ChatCompletionMessage{
			{Role: openai.ChatMessageRoleUser, Content: "bye"},
		})
		Expect(tracker.DeleteConversation("del-me")).To(BeTrue())
		Expect(tracker.GetConversation("del-me")).To(BeEmpty())
	})

	It("should return false when deleting a non-existent key", func() {
		Expect(tracker.DeleteConversation("no-such-key")).To(BeFalse())
	})

	It("should not return a deleted conversation in list", func() {
		tracker.SetConversation("a", []openai.ChatCompletionMessage{
			{Role: openai.ChatMessageRoleUser, Content: "1"},
		})
		tracker.SetConversation("b", []openai.ChatCompletionMessage{
			{Role: openai.ChatMessageRoleUser, Content: "2"},
		})
		tracker.DeleteConversation("a")

		metas := tracker.ListConversations()
		Expect(metas).To(HaveLen(1))
		Expect(metas[0].Key).To(Equal("b"))
	})

	// --- Delete then continue with previous_response_id ---

	It("should return empty conversation when continuing after delete", func() {
		msgs := []openai.ChatCompletionMessage{
			{Role: openai.ChatMessageRoleUser, Content: "hello"},
			{Role: openai.ChatMessageRoleAssistant, Content: "hi there"},
		}
		tracker.SetConversation("resp-1", msgs)

		// Admin deletes the context
		tracker.DeleteConversation("resp-1")

		// Client tries to continue the conversation with the deleted ID
		conv := tracker.GetConversation("resp-1")
		Expect(conv).To(BeEmpty())
	})

	// --- Concurrent access ---

	It("should handle concurrent reads, writes, lists, and deletes without panic", func() {
		const goroutines = 20
		const opsPerGoroutine = 50

		var wg sync.WaitGroup
		wg.Add(goroutines)

		for g := 0; g < goroutines; g++ {
			go func(id int) {
				defer GinkgoRecover()
				defer wg.Done()

				key := fmt.Sprintf("conc-%d", id)
				msg := openai.ChatCompletionMessage{
					Role:    openai.ChatMessageRoleUser,
					Content: fmt.Sprintf("msg-%d", id),
				}

				for i := 0; i < opsPerGoroutine; i++ {
					switch i % 5 {
					case 0:
						tracker.AddMessage(key, msg)
					case 1:
						tracker.GetConversation(key)
					case 2:
						tracker.SetConversation(key, []openai.ChatCompletionMessage{msg})
					case 3:
						tracker.ListConversations()
					case 4:
						tracker.DeleteConversation(key)
					}
				}
			}(g)
		}

		wg.Wait()
	})
})
