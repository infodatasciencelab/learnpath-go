package llm_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"

	"github.com/anthropics/anthropic-sdk-go/option"

	"github.com/infodatasciencelab/learnpath-go/internal/llm"
)

// TestAnthropicAdapter points the live client at a local test server, never at
// the real API: it checks the request the SDK sends and how the canned answer
// is mapped back.
func TestAnthropicAdapter(t *testing.T) {
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/messages" {
			http.NotFound(w, r)
			return
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read request body: %v", err)
		}
		if err := json.Unmarshal(body, &got); err != nil {
			t.Errorf("request body is not JSON: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, err = io.WriteString(w, `{
			"id": "msg_test", "type": "message", "role": "assistant", "model": "claude-haiku-5-5",
			"stop_reason": "tool_use", "stop_sequence": null,
			"usage": {"input_tokens": 10, "output_tokens": 5},
			"content": [
				{"type": "thinking", "thinking": "", "signature": "sig-resp"},
				{"type": "redacted_thinking", "data": "data-resp"},
				{"type": "text", "text": "Let me look."},
				{"type": "tool_use", "id": "toolu_1", "name": "search_skills", "input": {"query": "go"}}
			]
		}`)
		if err != nil {
			t.Errorf("write response: %v", err)
		}
	}))
	defer srv.Close()

	a := llm.NewAnthropic("test-key", option.WithBaseURL(srv.URL), option.WithMaxRetries(0))
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	resp, err := a.Complete(ctx, llm.Request{
		System:    "You pick skills.",
		MaxTokens: 1000,
		Tools: []llm.Tool{{Name: "search_skills", Description: "Search.",
			Properties: map[string]any{"query": map[string]any{"type": "string"}}, Required: []string{"query"}}},
		Messages: []llm.Message{
			{Role: llm.RoleUser, Content: []llm.Block{{Type: llm.BlockText, Text: "Project: a chat server"}}},
			{Role: llm.RoleAssistant, Content: []llm.Block{
				{Type: llm.BlockThinking, Signature: "sig-req"},
				{Type: llm.BlockRedactedThinking, Data: "data-req"},
				{Type: llm.BlockToolUse, ID: "toolu_0", Name: "search_skills", Input: json.RawMessage(`{"query":"chat"}`)},
			}},
			{Role: llm.RoleUser, Content: []llm.Block{{Type: llm.BlockToolResult, ToolUseID: "toolu_0", Content: "[]", IsError: false}}},
		},
	})
	if err != nil {
		t.Fatalf("Complete: %v", err)
	}

	want := llm.Response{StopReason: "tool_use", Content: []llm.Block{
		{Type: llm.BlockThinking, Signature: "sig-resp"},
		{Type: llm.BlockRedactedThinking, Data: "data-resp"},
		{Type: llm.BlockText, Text: "Let me look."},
		{Type: llm.BlockToolUse, ID: "toolu_1", Name: "search_skills", Input: json.RawMessage(`{"query": "go"}`)},
	}}
	if !reflect.DeepEqual(resp, want) {
		t.Errorf("response = %+v\nwant       %+v", resp, want)
	}

	checks := []struct {
		name string
		got  any
		want any
	}{
		{"model", got["model"], llm.Model},
		{"max_tokens", got["max_tokens"], float64(1000)},
		{"system text", dig(got, "system", 0, "text"), "You pick skills."},
		{"tool name", dig(got, "tools", 0, "name"), "search_skills"},
		{"tool schema type", dig(got, "tools", 0, "input_schema", "type"), "object"},
		{"tool required", dig(got, "tools", 0, "input_schema", "required", 0), "query"},
		{"first message role", dig(got, "messages", 0, "role"), "user"},
		{"assistant thinking type", dig(got, "messages", 1, "content", 0, "type"), "thinking"},
		{"assistant thinking signature", dig(got, "messages", 1, "content", 0, "signature"), "sig-req"},
		{"assistant thinking text sent even when empty", dig(got, "messages", 1, "content", 0, "thinking"), ""},
		{"assistant redacted_thinking type", dig(got, "messages", 1, "content", 1, "type"), "redacted_thinking"},
		{"assistant redacted_thinking data", dig(got, "messages", 1, "content", 1, "data"), "data-req"},
		{"assistant tool_use id", dig(got, "messages", 1, "content", 2, "id"), "toolu_0"},
		{"tool_result id", dig(got, "messages", 2, "content", 0, "tool_use_id"), "toolu_0"},
		{"no tool_choice (auto)", got["tool_choice"], nil},
	}
	for _, c := range checks {
		if !reflect.DeepEqual(c.got, c.want) {
			t.Errorf("request %s = %v, want %v", c.name, c.got, c.want)
		}
	}
}

// dig walks decoded JSON by map keys and slice indexes; nil if absent.
func dig(v any, path ...any) any {
	for _, p := range path {
		switch k := p.(type) {
		case string:
			m, ok := v.(map[string]any)
			if !ok {
				return nil
			}
			v = m[k]
		case int:
			s, ok := v.([]any)
			if !ok || k >= len(s) {
				return nil
			}
			v = s[k]
		}
	}
	return v
}
