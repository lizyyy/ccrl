package types

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/sashabaranov/go-openai"
)

func TestToChatCompletionMessages(t *testing.T) {
	tests := []struct {
		name     string
		payload  string
		expected []openai.ChatCompletionMessage
	}{
		// ---- string input ----
		{
			name:    "string input",
			payload: `{"model":"m","input":"hello world"}`,
			expected: []openai.ChatCompletionMessage{
				{Role: "user", Content: "hello world"},
			},
		},
		{
			name:     "empty string input",
			payload:  `{"model":"m","input":""}`,
			expected: []openai.ChatCompletionMessage{},
		},

		// ---- messages with string content ----
		{
			name:    "message with string content",
			payload: `{"model":"m","input":[{"role":"user","content":"hi there"}]}`,
			expected: []openai.ChatCompletionMessage{
				{Role: "user", Content: "hi there"},
			},
		},
		{
			name: "multiple messages with string content",
			payload: `{"model":"m","input":[
				{"role":"user","content":"question"},
				{"role":"assistant","content":"answer"},
				{"role":"user","content":"follow-up"}
			]}`,
			expected: []openai.ChatCompletionMessage{
				{Role: "user", Content: "question"},
				{Role: "assistant", Content: "answer"},
				{Role: "user", Content: "follow-up"},
			},
		},

		// ---- content items with "text" type ----
		{
			name: "content items with text type",
			payload: `{"model":"m","input":[
				{"role":"user","content":[{"type":"text","text":"hello"}]}
			]}`,
			expected: []openai.ChatCompletionMessage{
				{Role: "user", Content: "hello"},
			},
		},

		// ---- content items with "input_text" type (OpenAI Responses API style) ----
		{
			name: "content items with input_text type",
			payload: `{"model":"m","input":[
				{"role":"user","content":[{"type":"input_text","text":"hello from responses api"}]}
			]}`,
			expected: []openai.ChatCompletionMessage{
				{Role: "user", Content: "hello from responses api"},
			},
		},

		// ---- content items with "image" type ----
		{
			name: "content items with image type",
			payload: `{"model":"m","input":[
				{"role":"user","content":[{"type":"image","image_url":"https://example.com/img.png"}]}
			]}`,
			expected: []openai.ChatCompletionMessage{
				{
					Role: "user",
					MultiContent: []openai.ChatMessagePart{
						{Type: "image", ImageURL: &openai.ChatMessageImageURL{URL: "https://example.com/img.png"}},
					},
				},
			},
		},

		// ---- content items with "input_image" type (OpenAI Responses API style) ----
		{
			name: "content items with input_image type",
			payload: `{"model":"m","input":[
				{"role":"user","content":[{"type":"input_image","image_url":"https://example.com/photo.jpg"}]}
			]}`,
			expected: []openai.ChatCompletionMessage{
				{
					Role: "user",
					MultiContent: []openai.ChatMessagePart{
						{Type: "image", ImageURL: &openai.ChatMessageImageURL{URL: "https://example.com/photo.jpg"}},
					},
				},
			},
		},

		// ---- input_image with detail ----
		{
			name: "input_image with detail field",
			payload: `{"model":"m","input":[
				{"role":"user","content":[{"type":"input_image","image_url":"https://example.com/hires.png","detail":"high"}]}
			]}`,
			expected: []openai.ChatCompletionMessage{
				{
					Role: "user",
					MultiContent: []openai.ChatMessagePart{
						{Type: "image", ImageURL: &openai.ChatMessageImageURL{URL: "https://example.com/hires.png", Detail: "high"}},
					},
				},
			},
		},

		// ---- mixed input_text + input_image ----
		{
			name: "mixed input_text and input_image",
			payload: `{"model":"m","input":[
				{"role":"user","content":[
					{"type":"input_text","text":"describe this image"},
					{"type":"input_image","image_url":"https://example.com/photo.jpg"}
				]}
			]}`,
			expected: []openai.ChatCompletionMessage{
				{
					Role: "user",
					MultiContent: []openai.ChatMessagePart{
						{Type: "text", Text: "describe this image"},
						{Type: "image", ImageURL: &openai.ChatMessageImageURL{URL: "https://example.com/photo.jpg"}},
					},
				},
			},
		},

		// ---- mixed text + image (old style) ----
		{
			name: "mixed text and image old style",
			payload: `{"model":"m","input":[
				{"role":"user","content":[
					{"type":"text","text":"what is this?"},
					{"type":"image","image_url":"https://example.com/old.png"}
				]}
			]}`,
			expected: []openai.ChatCompletionMessage{
				{
					Role: "user",
					MultiContent: []openai.ChatMessagePart{
						{Type: "text", Text: "what is this?"},
						{Type: "image", ImageURL: &openai.ChatMessageImageURL{URL: "https://example.com/old.png"}},
					},
				},
			},
		},

		// ---- function_call ----
		{
			name: "function_call message",
			payload: `{"model":"m","input":[
				{"type":"function_call","call_id":"call_1","name":"get_weather","arguments":"{\"city\":\"NYC\"}"}
			]}`,
			expected: []openai.ChatCompletionMessage{
				{
					Role: "assistant",
					ToolCalls: []openai.ToolCall{
						{
							Type: "function",
							ID:   "call_1",
							Function: openai.FunctionCall{
								Name:      "get_weather",
								Arguments: `{"city":"NYC"}`,
							},
						},
					},
				},
			},
		},

		// ---- function_call_output ----
		{
			name: "function_call_output message",
			payload: `{"model":"m","input":[
				{"type":"function_call_output","call_id":"call_1","output":"sunny, 72F"}
			]}`,
			expected: []openai.ChatCompletionMessage{
				{Role: "tool", Content: "sunny, 72F", ToolCallID: "call_1"},
			},
		},

		// ---- full round-trip: user + function_call + function_call_output + user follow-up ----
		{
			name: "full conversation with function calls",
			payload: `{"model":"m","input":[
				{"role":"user","content":"What is the weather in NYC?"},
				{"type":"function_call","call_id":"call_1","name":"get_weather","arguments":"{\"city\":\"NYC\"}"},
				{"type":"function_call_output","call_id":"call_1","output":"sunny"},
				{"role":"user","content":"Thanks!"}
			]}`,
			expected: []openai.ChatCompletionMessage{
				{Role: "user", Content: "What is the weather in NYC?"},
				{
					Role: "assistant",
					ToolCalls: []openai.ToolCall{
						{
							Type: "function",
							ID:   "call_1",
							Function: openai.FunctionCall{
								Name:      "get_weather",
								Arguments: `{"city":"NYC"}`,
							},
						},
					},
				},
				{Role: "tool", Content: "sunny", ToolCallID: "call_1"},
				{Role: "user", Content: "Thanks!"},
			},
		},

		// ---- multimodal user message followed by text-only follow-up ----
		{
			name: "multimodal then text-only messages",
			payload: `{"model":"m","input":[
				{"role":"user","content":[
					{"type":"input_text","text":"what animal is this?"},
					{"type":"input_image","image_url":"https://example.com/cat.jpg","detail":"low"}
				]},
				{"role":"assistant","content":"It is a cat."},
				{"role":"user","content":"Are you sure?"}
			]}`,
			expected: []openai.ChatCompletionMessage{
				{
					Role: "user",
					MultiContent: []openai.ChatMessagePart{
						{Type: "text", Text: "what animal is this?"},
						{Type: "image", ImageURL: &openai.ChatMessageImageURL{URL: "https://example.com/cat.jpg", Detail: "low"}},
					},
				},
				{Role: "assistant", Content: "It is a cat."},
				{Role: "user", Content: "Are you sure?"},
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var req RequestBody
			if err := json.Unmarshal([]byte(tc.payload), &req); err != nil {
				t.Fatalf("failed to unmarshal payload: %v", err)
			}
			got := req.ToChatCompletionMessages()
			if !reflect.DeepEqual(got, tc.expected) {
				t.Errorf("mismatch\n got:  %+v\nwant: %+v", formatMessages(got), formatMessages(tc.expected))
			}
		})
	}
}

// formatMessages provides readable output for debugging failures.
func formatMessages(msgs []openai.ChatCompletionMessage) []string {
	out := make([]string, len(msgs))
	for i, m := range msgs {
		b, _ := json.MarshalIndent(m, "", "  ")
		out[i] = string(b)
	}
	return out
}
