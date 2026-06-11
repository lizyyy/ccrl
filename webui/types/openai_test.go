package types

import (
	"encoding/json"
	"testing"
)

// helper to create a string pointer
func sp(s string) *string { return &s }

func TestInputUnmarshal(t *testing.T) {
	tests := []struct {
		name      string
		json      string
		wantText  bool
		wantMsgs  bool
		textValue string
		msgCount  int
	}{
		{
			name:      "plain string input",
			json:      `"hello world"`,
			wantText:  true,
			textValue: "hello world",
		},
		{
			name:     "messages input with role",
			json:     `[{"role":"user","content":"hi"}]`,
			wantMsgs: true,
			msgCount: 1,
		},
		{
			name:     "messages input with function_call",
			json:     `[{"type":"function_call","call_id":"c1","name":"search","arguments":"{}"}]`,
			wantMsgs: true,
			msgCount: 1,
		},
		{
			name:     "messages input with function_call_output",
			json:     `[{"type":"function_call_output","call_id":"c1","output":"result"}]`,
			wantMsgs: true,
			msgCount: 1,
		},
		{
			name:      "empty string input",
			json:      `""`,
			wantText:  true,
			textValue: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var input Input
			if err := json.Unmarshal([]byte(tt.json), &input); err != nil {
				t.Fatalf("Unmarshal error: %v", err)
			}
			if tt.wantText && !input.IsText() {
				t.Error("expected IsText() == true")
			}
			if tt.wantMsgs && !input.IsMessages() {
				t.Error("expected IsMessages() == true")
			}
			if tt.wantText && input.GetText() != tt.textValue {
				t.Errorf("GetText() = %q, want %q", input.GetText(), tt.textValue)
			}
			if tt.wantMsgs && len(input.GetMessages()) != tt.msgCount {
				t.Errorf("len(GetMessages()) = %d, want %d", len(input.GetMessages()), tt.msgCount)
			}
		})
	}
}

func TestContentUnmarshal(t *testing.T) {
	tests := []struct {
		name      string
		json      string
		wantText  bool
		wantItems bool
		textValue string
		itemCount int
	}{
		{
			name:      "plain string content",
			json:      `"just text"`,
			wantText:  true,
			textValue: "just text",
		},
		{
			name:      "array with input_text",
			json:      `[{"type":"input_text","text":"hello"}]`,
			wantItems: true,
			itemCount: 1,
		},
		{
			name:      "array with input_image",
			json:      `[{"type":"input_image","image_url":"https://example.com/img.png"}]`,
			wantItems: true,
			itemCount: 1,
		},
		{
			name:      "array with input_file (file_data)",
			json:      `[{"type":"input_file","filename":"doc.pdf","file_data":"data:application/pdf;base64,abc"}]`,
			wantItems: true,
			itemCount: 1,
		},
		{
			name:      "array with input_file (file_id)",
			json:      `[{"type":"input_file","filename":"report.pdf","file_id":"file-abc123"}]`,
			wantItems: true,
			itemCount: 1,
		},
		{
			name:      "mixed multimodal content",
			json:      `[{"type":"input_text","text":"describe this"},{"type":"input_image","image_url":"https://example.com/photo.jpg"}]`,
			wantItems: true,
			itemCount: 2,
		},
		{
			name:      "legacy text type",
			json:      `[{"type":"text","text":"legacy"}]`,
			wantItems: true,
			itemCount: 1,
		},
		{
			name:      "legacy image type",
			json:      `[{"type":"image","image_url":"https://example.com/old.png"}]`,
			wantItems: true,
			itemCount: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var content Content
			if err := json.Unmarshal([]byte(tt.json), &content); err != nil {
				t.Fatalf("Unmarshal error: %v", err)
			}
			if tt.wantText && !content.IsText() {
				t.Error("expected IsText() == true")
			}
			if tt.wantItems && !content.IsItems() {
				t.Error("expected IsItems() == true")
			}
			if tt.wantText && content.GetText() != tt.textValue {
				t.Errorf("GetText() = %q, want %q", content.GetText(), tt.textValue)
			}
			if tt.wantItems && len(content.GetItems()) != tt.itemCount {
				t.Errorf("len(GetItems()) = %d, want %d", len(content.GetItems()), tt.itemCount)
			}
		})
	}
}

func TestRequestBodyToChatCompletionMessages(t *testing.T) {
	tests := []struct {
		name       string
		json       string
		wantCount  int
		wantRoles  []string
		wantChecks []func(t *testing.T, msg json.RawMessage) // per-message checks
	}{
		{
			name:      "string input becomes single user message",
			json:      `{"model":"test","input":"hello"}`,
			wantCount: 1,
			wantRoles: []string{"user"},
		},
		{
			name: "messages with plain text content",
			json: `{
				"model":"test",
				"input":[{"role":"user","content":"hi there"}]
			}`,
			wantCount: 1,
			wantRoles: []string{"user"},
		},
		{
			name: "messages with input_text content items",
			json: `{
				"model":"test",
				"input":[{"role":"user","content":[{"type":"input_text","text":"describe"}]}]
			}`,
			wantCount: 1,
			wantRoles: []string{"user"},
		},
		{
			name: "messages with input_image triggers multimodal",
			json: `{
				"model":"test",
				"input":[{"role":"user","content":[
					{"type":"input_text","text":"what is this?"},
					{"type":"input_image","image_url":"https://example.com/img.png"}
				]}]
			}`,
			wantCount: 1,
			wantRoles: []string{"user"},
		},
		{
			name: "messages with legacy text and image types",
			json: `{
				"model":"test",
				"input":[{"role":"user","content":[
					{"type":"text","text":"look at this"},
					{"type":"image","image_url":"https://example.com/photo.jpg"}
				]}]
			}`,
			wantCount: 1,
			wantRoles: []string{"user"},
		},
		{
			name: "function_call message",
			json: `{
				"model":"test",
				"input":[
					{"type":"function_call","call_id":"call_1","name":"search","arguments":"{\"q\":\"test\"}"},
					{"type":"function_call_output","call_id":"call_1","output":"found it"}
				]
			}`,
			wantCount: 2,
			wantRoles: []string{"assistant", "tool"},
		},
		{
			name: "multiple text items merged into one message",
			json: `{
				"model":"test",
				"input":[{"role":"user","content":[
					{"type":"input_text","text":"part one "},
					{"type":"input_text","text":"part two"}
				]}]
			}`,
			wantCount: 1,
			wantRoles: []string{"user"},
		},
		{
			name: "input_file with image filename",
			json: `{
				"model":"test",
				"input":[{"role":"user","content":[
					{"type":"input_text","text":"analyze"},
					{"type":"input_file","filename":"chart.png","file_data":"data:image/png;base64,iVBOR"}
				]}]
			}`,
			wantCount: 1,
			wantRoles: []string{"user"},
		},
		{
			name: "input_file with non-image filename becomes text",
			json: `{
				"model":"test",
				"input":[{"role":"user","content":[
					{"type":"input_file","filename":"data.csv","file_data":"a,b,c"}
				]}]
			}`,
			wantCount: 1,
			wantRoles: []string{"user"},
		},
		{
			name: "input_file with file_id for image",
			json: `{
				"model":"test",
				"input":[{"role":"user","content":[
					{"type":"input_text","text":"look"},
					{"type":"input_file","filename":"photo.jpg","file_id":"file-xyz"}
				]}]
			}`,
			wantCount: 1,
			wantRoles: []string{"user"},
		},
		{
			name: "mixed conversation: user, assistant, function_call, tool",
			json: `{
				"model":"test",
				"input":[
					{"role":"user","content":"search for cats"},
					{"role":"assistant","content":"let me search"},
					{"type":"function_call","call_id":"c1","name":"search","arguments":"{\"q\":\"cats\"}"},
					{"type":"function_call_output","call_id":"c1","output":"cat results"},
					{"role":"assistant","content":"here are cats"}
				]
			}`,
			wantCount: 5,
			wantRoles: []string{"user", "assistant", "assistant", "tool", "assistant"},
		},
		{
			name: "empty input produces no messages",
			json: `{"model":"test","input":""}`,
			wantCount: 0,
			wantRoles: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var req RequestBody
			if err := json.Unmarshal([]byte(tt.json), &req); err != nil {
				t.Fatalf("Unmarshal error: %v", err)
			}

			msgs := req.ToChatCompletionMessages()

			if len(msgs) != tt.wantCount {
				t.Fatalf("got %d messages, want %d", len(msgs), tt.wantCount)
			}

			if tt.wantRoles != nil {
				for i, wantRole := range tt.wantRoles {
					if i >= len(msgs) {
						t.Fatalf("missing message at index %d", i)
					}
					if msgs[i].Role != wantRole {
						t.Errorf("message[%d].Role = %q, want %q", i, msgs[i].Role, wantRole)
					}
				}
			}
		})
	}
}

func TestToChatCompletionMessages_MultimodalContent(t *testing.T) {
	// Verify that multimodal messages use MultiContent field correctly
	t.Run("input_text + input_image produces MultiContent", func(t *testing.T) {
		raw := `{
			"model":"test",
			"input":[{"role":"user","content":[
				{"type":"input_text","text":"describe this image"},
				{"type":"input_image","image_url":"https://example.com/cat.jpg"}
			]}]
		}`
		var req RequestBody
		if err := json.Unmarshal([]byte(raw), &req); err != nil {
			t.Fatal(err)
		}
		msgs := req.ToChatCompletionMessages()
		if len(msgs) != 1 {
			t.Fatalf("expected 1 message, got %d", len(msgs))
		}
		msg := msgs[0]
		if msg.Role != "user" {
			t.Errorf("Role = %q, want %q", msg.Role, "user")
		}
		if len(msg.MultiContent) != 2 {
			t.Fatalf("expected 2 MultiContent parts, got %d", len(msg.MultiContent))
		}
		if msg.MultiContent[0].Type != "text" || msg.MultiContent[0].Text != "describe this image" {
			t.Errorf("part[0] = %+v, want text part", msg.MultiContent[0])
		}
		if msg.MultiContent[1].Type != "image_url" {
			t.Errorf("part[1].Type = %q, want %q", msg.MultiContent[1].Type, "image_url")
		}
		if msg.MultiContent[1].ImageURL == nil || msg.MultiContent[1].ImageURL.URL != "https://example.com/cat.jpg" {
			t.Errorf("part[1].ImageURL = %+v, want URL https://example.com/cat.jpg", msg.MultiContent[1].ImageURL)
		}
	})

	t.Run("text-only content items merged into single Content string", func(t *testing.T) {
		raw := `{
			"model":"test",
			"input":[{"role":"user","content":[
				{"type":"input_text","text":"hello "},
				{"type":"input_text","text":"world"}
			]}]
		}`
		var req RequestBody
		if err := json.Unmarshal([]byte(raw), &req); err != nil {
			t.Fatal(err)
		}
		msgs := req.ToChatCompletionMessages()
		if len(msgs) != 1 {
			t.Fatalf("expected 1 message, got %d", len(msgs))
		}
		if msgs[0].Content != "hello world" {
			t.Errorf("Content = %q, want %q", msgs[0].Content, "hello world")
		}
	})

	t.Run("function_call produces ToolCalls", func(t *testing.T) {
		raw := `{
			"model":"test",
			"input":[{"type":"function_call","call_id":"call_abc","name":"get_weather","arguments":"{\"city\":\"NYC\"}"}]
		}`
		var req RequestBody
		if err := json.Unmarshal([]byte(raw), &req); err != nil {
			t.Fatal(err)
		}
		msgs := req.ToChatCompletionMessages()
		if len(msgs) != 1 {
			t.Fatalf("expected 1 message, got %d", len(msgs))
		}
		msg := msgs[0]
		if msg.Role != "assistant" {
			t.Errorf("Role = %q, want %q", msg.Role, "assistant")
		}
		if len(msg.ToolCalls) != 1 {
			t.Fatalf("expected 1 ToolCall, got %d", len(msg.ToolCalls))
		}
		tc := msg.ToolCalls[0]
		if tc.ID != "call_abc" {
			t.Errorf("ToolCall.ID = %q, want %q", tc.ID, "call_abc")
		}
		if tc.Function.Name != "get_weather" {
			t.Errorf("ToolCall.Function.Name = %q, want %q", tc.Function.Name, "get_weather")
		}
		if tc.Function.Arguments != `{"city":"NYC"}` {
			t.Errorf("ToolCall.Function.Arguments = %q", tc.Function.Arguments)
		}
	})

	t.Run("function_call_output produces tool message", func(t *testing.T) {
		raw := `{
			"model":"test",
			"input":[{"type":"function_call_output","call_id":"call_abc","output":"sunny, 25C"}]
		}`
		var req RequestBody
		if err := json.Unmarshal([]byte(raw), &req); err != nil {
			t.Fatal(err)
		}
		msgs := req.ToChatCompletionMessages()
		if len(msgs) != 1 {
			t.Fatalf("expected 1 message, got %d", len(msgs))
		}
		msg := msgs[0]
		if msg.Role != "tool" {
			t.Errorf("Role = %q, want %q", msg.Role, "tool")
		}
		if msg.Content != "sunny, 25C" {
			t.Errorf("Content = %q, want %q", msg.Content, "sunny, 25C")
		}
		if msg.ToolCallID != "call_abc" {
			t.Errorf("ToolCallID = %q, want %q", msg.ToolCallID, "call_abc")
		}
	})
}

func TestIsImageFilename(t *testing.T) {
	tests := []struct {
		name     string
		filename string
		want     bool
	}{
		{"png", "photo.png", true},
		{"jpg", "photo.jpg", true},
		{"jpeg", "photo.jpeg", true},
		{"gif", "anim.gif", true},
		{"webp", "image.webp", true},
		{"bmp", "scan.bmp", true},
		{"svg", "icon.svg", true},
		{"uppercase", "PHOTO.PNG", true},
		{"pdf", "document.pdf", false},
		{"csv", "data.csv", false},
		{"txt", "readme.txt", false},
		{"empty", "", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := isImageFilename(tt.filename)
			if got != tt.want {
				t.Errorf("isImageFilename(%q) = %v, want %v", tt.filename, got, tt.want)
			}
		})
	}
}

func TestMessageHelpers(t *testing.T) {
	t.Run("IsFunctionCall", func(t *testing.T) {
		m := Message{Type: "function_call"}
		if !m.IsFunctionCall() {
			t.Error("expected IsFunctionCall() == true")
		}
		if m.IsFunctionCallOutput() {
			t.Error("expected IsFunctionCallOutput() == false")
		}
	})

	t.Run("IsFunctionCallOutput", func(t *testing.T) {
		m := Message{Type: "function_call_output"}
		if !m.IsFunctionCallOutput() {
			t.Error("expected IsFunctionCallOutput() == true")
		}
		if m.IsFunctionCall() {
			t.Error("expected IsFunctionCall() == false")
		}
	})

	t.Run("IsInputMessage", func(t *testing.T) {
		m := Message{Role: sp("user")}
		if !m.IsInputMessage() {
			t.Error("expected IsInputMessage() == true")
		}
	})

	t.Run("IsValidFunctionCallOutput valid", func(t *testing.T) {
		m := Message{
			Type:   "function_call_output",
			CallId: sp("c1"),
			Output: sp("result"),
		}
		ok, err := m.IsValidFunctionCallOutput()
		if !ok {
			t.Errorf("expected valid, got error: %v", err)
		}
	})

	t.Run("IsValidFunctionCallOutput missing fields", func(t *testing.T) {
		m := Message{Type: "function_call_output"}
		ok, _ := m.IsValidFunctionCallOutput()
		if ok {
			t.Error("expected invalid for missing fields")
		}
	})
}

func TestRequestBodyUnmarshalFullPayloads(t *testing.T) {
	// Test realistic OpenAI Responses API payloads

	t.Run("OpenAI-style multimodal payload", func(t *testing.T) {
		raw := `{
			"model": "gpt-4o",
			"input": [
				{
					"role": "user",
					"content": [
						{"type": "input_text", "text": "What's in this image?"},
						{"type": "input_image", "image_url": "https://example.com/photo.jpg"}
					]
				}
			],
			"temperature": 0.7
		}`
		var req RequestBody
		if err := json.Unmarshal([]byte(raw), &req); err != nil {
			t.Fatalf("Unmarshal error: %v", err)
		}
		if req.Model != "gpt-4o" {
			t.Errorf("Model = %q, want %q", req.Model, "gpt-4o")
		}
		if !req.Input.IsMessages() {
			t.Fatal("expected Input to be messages")
		}
		msgs := req.Input.GetMessages()
		if len(msgs) != 1 {
			t.Fatalf("expected 1 message, got %d", len(msgs))
		}
		if !msgs[0].IsInputMessage() {
			t.Fatal("expected input message")
		}
		if !msgs[0].Content.IsItems() {
			t.Fatal("expected content items")
		}
		items := msgs[0].Content.GetItems()
		if len(items) != 2 {
			t.Fatalf("expected 2 content items, got %d", len(items))
		}
		if items[0].Type != "input_text" || items[0].Text != "What's in this image?" {
			t.Errorf("item[0] = %+v", items[0])
		}
		if items[1].Type != "input_image" || items[1].ImageURL != "https://example.com/photo.jpg" {
			t.Errorf("item[1] = %+v", items[1])
		}
	})

	t.Run("OpenAI-style file upload payload", func(t *testing.T) {
		raw := `{
			"model": "gpt-4o",
			"input": [
				{
					"role": "user",
					"content": [
						{"type": "input_text", "text": "Summarize this document"},
						{"type": "input_file", "filename": "report.pdf", "file_data": "data:application/pdf;base64,JVBER"}
					]
				}
			]
		}`
		var req RequestBody
		if err := json.Unmarshal([]byte(raw), &req); err != nil {
			t.Fatalf("Unmarshal error: %v", err)
		}
		items := req.Input.GetMessages()[0].Content.GetItems()
		if items[1].Type != "input_file" {
			t.Errorf("item[1].Type = %q, want input_file", items[1].Type)
		}
		if items[1].Filename != "report.pdf" {
			t.Errorf("item[1].Filename = %q, want report.pdf", items[1].Filename)
		}
		if items[1].FileData != "data:application/pdf;base64,JVBER" {
			t.Errorf("item[1].FileData = %q", items[1].FileData)
		}
	})

	t.Run("tool call round-trip payload", func(t *testing.T) {
		raw := `{
			"model": "gpt-4o",
			"input": [
				{"role": "user", "content": "What's the weather in NYC?"},
				{"role": "assistant", "content": "Let me check the weather."},
				{"type": "function_call", "call_id": "call_xyz", "name": "get_weather", "arguments": "{\"city\":\"NYC\"}"},
				{"type": "function_call_output", "call_id": "call_xyz", "output": "Sunny, 72F"},
				{"role": "assistant", "content": "It's sunny and 72F in NYC."}
			]
		}`
		var req RequestBody
		if err := json.Unmarshal([]byte(raw), &req); err != nil {
			t.Fatalf("Unmarshal error: %v", err)
		}
		msgs := req.ToChatCompletionMessages()
		if len(msgs) != 5 {
			t.Fatalf("expected 5 messages, got %d", len(msgs))
		}
		// Verify roles
		expectedRoles := []string{"user", "assistant", "assistant", "tool", "assistant"}
		for i, want := range expectedRoles {
			if msgs[i].Role != want {
				t.Errorf("msg[%d].Role = %q, want %q", i, msgs[i].Role, want)
			}
		}
		// Verify tool call
		if len(msgs[2].ToolCalls) != 1 {
			t.Fatalf("expected 1 tool call in msg[2], got %d", len(msgs[2].ToolCalls))
		}
		// Verify tool output
		if msgs[3].ToolCallID != "call_xyz" || msgs[3].Content != "Sunny, 72F" {
			t.Errorf("msg[3] = %+v", msgs[3])
		}
	})
}
