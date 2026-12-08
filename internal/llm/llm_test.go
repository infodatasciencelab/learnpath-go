package llm_test

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/infodatasciencelab/learnpath-go/internal/llm"
	"github.com/infodatasciencelab/learnpath-go/internal/llm/llmtest"
)

func TestGuard(t *testing.T) {
	resp := func(stop string, blocks ...llm.Block) llmtest.Step {
		return llmtest.Step{Response: llm.Response{StopReason: stop, Content: blocks}}
	}
	text := func(s string) llm.Block { return llm.Block{Type: llm.BlockText, Text: s} }
	use := func(id, name, input string) llm.Block {
		return llm.Block{Type: llm.BlockToolUse, ID: id, Name: name, Input: json.RawMessage(input)}
	}
	many := make([]llm.Block, 21)
	for i := range many {
		many[i] = text("x")
	}

	tests := []struct {
		name    string
		step    llmtest.Step
		wantErr error
		wantMsg string
	}{
		{name: "end_turn with text passes", step: resp(llm.StopEndTurn, text("hello"))},
		{name: "tool_use passes", step: resp(llm.StopToolUse, text("searching"), use("t1", "search_skills", `{"query":"go"}`))},
		{name: "stop_sequence passes", step: resp(llm.StopSequence, text("x"))},
		{name: "call error", step: llmtest.Step{Err: errors.New("connection reset")}, wantErr: llm.ErrCall, wantMsg: "connection reset"},
		{name: "refusal", step: resp(llm.StopRefusal, text("no")), wantErr: llm.ErrRefusal},
		{name: "max_tokens", step: resp(llm.StopMaxTokens, text("cut off")), wantErr: llm.ErrMaxTokens},
		{name: "unknown stop reason", step: resp("pause_turn"), wantErr: llm.ErrStopReason, wantMsg: "pause_turn"},
		{name: "empty stop reason", step: resp(""), wantErr: llm.ErrStopReason},
		{name: "too many blocks", step: resp(llm.StopEndTurn, many...), wantErr: llm.ErrMalformed, wantMsg: "21 content blocks"},
		{name: "text too long", step: resp(llm.StopEndTurn, text(strings.Repeat("a", 8001))), wantErr: llm.ErrMalformed, wantMsg: "text of 8001 bytes"},
		{name: "tool_use without id", step: resp(llm.StopToolUse, use("", "search_skills", `{}`)), wantErr: llm.ErrMalformed, wantMsg: "id missing"},
		{name: "tool_use without name", step: resp(llm.StopToolUse, use("t1", "", `{}`)), wantErr: llm.ErrMalformed, wantMsg: "tool name"},
		{name: "tool_use with invalid JSON", step: resp(llm.StopToolUse, use("t1", "search_skills", `{"query":`)), wantErr: llm.ErrMalformed, wantMsg: "not valid JSON"},
		{name: "tool_use input too long", step: resp(llm.StopToolUse, use("t1", "x", `"`+strings.Repeat("a", 16000)+`"`)), wantErr: llm.ErrMalformed, wantMsg: "tool input of"},
		{name: "unexpected block type", step: resp(llm.StopEndTurn, llm.Block{Type: "image"}), wantErr: llm.ErrMalformed, wantMsg: `unexpected type "image"`},
		{name: "thinking with empty text and a signature passes", step: resp(llm.StopToolUse,
			llm.Block{Type: llm.BlockThinking, Signature: "sig"}, use("t1", "search_skills", `{"query":"go"}`))},
		{name: "thinking with text passes", step: resp(llm.StopEndTurn, llm.Block{Type: llm.BlockThinking, Thinking: "a summary", Signature: "sig"}, text("x"))},
		{name: "redacted_thinking passes", step: resp(llm.StopToolUse,
			llm.Block{Type: llm.BlockRedactedThinking, Data: "opaque"}, use("t1", "search_skills", `{"query":"go"}`))},
		{name: "thinking without a signature", step: resp(llm.StopEndTurn, llm.Block{Type: llm.BlockThinking, Thinking: "x"}),
			wantErr: llm.ErrMalformed, wantMsg: "thinking signature missing"},
		{name: "thinking signature too long", step: resp(llm.StopEndTurn, llm.Block{Type: llm.BlockThinking, Signature: strings.Repeat("s", 256<<10+1)}),
			wantErr: llm.ErrMalformed, wantMsg: "thinking signature missing or too long"},
		{name: "thinking text too long", step: resp(llm.StopEndTurn, llm.Block{Type: llm.BlockThinking, Signature: "sig", Thinking: strings.Repeat("t", 256<<10+1)}),
			wantErr: llm.ErrMalformed, wantMsg: "thinking of"},
		{name: "redacted_thinking without data", step: resp(llm.StopEndTurn, llm.Block{Type: llm.BlockRedactedThinking}),
			wantErr: llm.ErrMalformed, wantMsg: "redacted_thinking data missing"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := llm.NewGuard(llmtest.NewScript(tt.step), time.Second)
			got, err := g.Complete(context.Background(), llm.Request{})
			if tt.wantErr == nil {
				if err != nil {
					t.Fatalf("Complete: %v", err)
				}
				if !reflect.DeepEqual(got, tt.step.Response) {
					t.Errorf("response = %+v, want it unchanged: %+v", got, tt.step.Response)
				}
				return
			}
			if !errors.Is(err, tt.wantErr) || !strings.Contains(err.Error(), tt.wantMsg) {
				t.Errorf("error = %v, want %v containing %q", err, tt.wantErr, tt.wantMsg)
			}
		})
	}
}

// slowAdvisor waits for its context to end.
type slowAdvisor struct{}

func (slowAdvisor) Complete(ctx context.Context, _ llm.Request) (llm.Response, error) {
	<-ctx.Done()
	return llm.Response{}, ctx.Err()
}

func TestGuardTimeout(t *testing.T) {
	g := llm.NewGuard(slowAdvisor{}, 20*time.Millisecond)
	start := time.Now()
	_, err := g.Complete(context.Background(), llm.Request{})
	if !errors.Is(err, llm.ErrCall) || !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("error = %v, want ErrCall wrapping DeadlineExceeded", err)
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Errorf("Complete took %v, the timeout did not apply", d)
	}
}

func TestFailing(t *testing.T) {
	_, err := llm.NewGuard(llm.Failing{}, time.Second).Complete(context.Background(), llm.Request{})
	if !errors.Is(err, llm.ErrCall) || !strings.Contains(err.Error(), "LLM_MODE=fail") {
		t.Errorf("error = %v, want ErrCall mentioning LLM_MODE=fail", err)
	}
}
