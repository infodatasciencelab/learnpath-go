// Package llm defines the small, provider-neutral view of a chat model the
// agent needs (the Advisor interface and its message types), the Guard every
// call goes through, and the advisors selected by LLM_MODE.
package llm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// Block types.
const (
	BlockText             = "text"
	BlockToolUse          = "tool_use"
	BlockToolResult       = "tool_result"
	BlockThinking         = "thinking"
	BlockRedactedThinking = "redacted_thinking"
)

// Block is one piece of message content. Which fields are set depends on Type:
// text uses Text; tool_use uses ID, Name and Input; tool_result uses
// ToolUseID, Content and IsError; thinking uses Thinking and Signature;
// redacted_thinking uses Data.
//
// Thinking blocks are opaque: the model's reasoning, which must go back to
// the model unmodified, in the same place, with the tool results that follow
// it. Nothing else may read, store or log them.
type Block struct {
	Type      string
	Text      string
	ID        string
	Name      string
	Input     json.RawMessage
	ToolUseID string
	Content   string
	IsError   bool
	Thinking  string
	Signature string
	Data      string
}

// Message roles.
const (
	RoleUser      = "user"
	RoleAssistant = "assistant"
)

// Message is one turn of the conversation.
type Message struct {
	Role    string
	Content []Block
}

// Tool describes a tool the model may call. Properties and Required are the
// matching parts of its JSON Schema input object.
type Tool struct {
	Name        string
	Description string
	Properties  map[string]any
	Required    []string
}

// Request is one call to the model.
type Request struct {
	System    string
	Messages  []Message
	Tools     []Tool
	MaxTokens int
}

// Stop reasons the Guard knows about.
const (
	StopEndTurn   = "end_turn"
	StopToolUse   = "tool_use"
	StopMaxTokens = "max_tokens"
	StopRefusal   = "refusal"
	StopSequence  = "stop_sequence"
)

// Response is the model's answer to one Request.
type Response struct {
	StopReason string
	Content    []Block
}

// Advisor is a chat model. Implementations: the Anthropic client (live),
// Failing (LLM_MODE=fail) and scripted fakes in tests.
type Advisor interface {
	Complete(ctx context.Context, req Request) (Response, error)
}

// Errors the Guard returns. Every one of them means "use the fallback".
var (
	ErrCall       = errors.New("model call failed")
	ErrRefusal    = errors.New("model refused")
	ErrMaxTokens  = errors.New("model hit the token limit")
	ErrStopReason = errors.New("unexpected stop reason")
	ErrMalformed  = errors.New("malformed model response")
)

// Limits on a response, checked by the Guard.
const (
	maxBlocks    = 20
	maxTextLen   = 8000
	maxInputLen  = 16000
	maxIDLen     = 200
	maxToolNames = 64
	// maxOpaqueLen bounds each field of a thinking block (text, signature,
	// redacted data). The text is empty unless summaries are asked for.
	maxOpaqueLen = 256 << 10
)

// Guard wraps an Advisor: every call gets a deadline, and the response is
// checked (stop reason first, then every block) before anyone reads it.
type Guard struct {
	next    Advisor
	timeout time.Duration
}

// NewGuard returns a Guard around next with a per-call timeout.
func NewGuard(next Advisor, timeout time.Duration) *Guard {
	return &Guard{next: next, timeout: timeout}
}

// Complete calls the wrapped Advisor and validates the response.
func (g *Guard) Complete(ctx context.Context, req Request) (Response, error) {
	ctx, cancel := context.WithTimeout(ctx, g.timeout)
	defer cancel()
	resp, err := g.next.Complete(ctx, req)
	if err != nil {
		return Response{}, fmt.Errorf("%w: %w", ErrCall, err)
	}
	switch resp.StopReason {
	case StopEndTurn, StopToolUse, StopSequence:
	case StopRefusal:
		return Response{}, ErrRefusal
	case StopMaxTokens:
		return Response{}, ErrMaxTokens
	default:
		return Response{}, fmt.Errorf("%w: %q", ErrStopReason, resp.StopReason)
	}
	if err := checkContent(resp.Content); err != nil {
		return Response{}, fmt.Errorf("%w: %w", ErrMalformed, err)
	}
	return resp, nil
}

func checkContent(blocks []Block) error {
	if len(blocks) > maxBlocks {
		return fmt.Errorf("%d content blocks, at most %d", len(blocks), maxBlocks)
	}
	for i, b := range blocks {
		switch b.Type {
		case BlockText:
			if len(b.Text) > maxTextLen {
				return fmt.Errorf("block %d: text of %d bytes, at most %d", i, len(b.Text), maxTextLen)
			}
		case BlockToolUse:
			switch {
			case b.ID == "" || len(b.ID) > maxIDLen:
				return fmt.Errorf("block %d: tool_use id missing or too long", i)
			case b.Name == "" || len(b.Name) > maxToolNames:
				return fmt.Errorf("block %d: tool name missing or too long", i)
			case len(b.Input) > maxInputLen:
				return fmt.Errorf("block %d: tool input of %d bytes, at most %d", i, len(b.Input), maxInputLen)
			case !json.Valid(b.Input):
				return fmt.Errorf("block %d: tool input is not valid JSON", i)
			}
		case BlockThinking:
			// The text may be empty (the default): the signature carries it.
			switch {
			case b.Signature == "" || len(b.Signature) > maxOpaqueLen:
				return fmt.Errorf("block %d: thinking signature missing or too long", i)
			case len(b.Thinking) > maxOpaqueLen:
				return fmt.Errorf("block %d: thinking of %d bytes, at most %d", i, len(b.Thinking), maxOpaqueLen)
			}
		case BlockRedactedThinking:
			if b.Data == "" || len(b.Data) > maxOpaqueLen {
				return fmt.Errorf("block %d: redacted_thinking data missing or too long", i)
			}
		default:
			return fmt.Errorf("block %d: unexpected type %q", i, b.Type)
		}
	}
	return nil
}

// Failing is the Advisor for LLM_MODE=fail: every call fails, so the
// fallback can be shown on demand.
type Failing struct{}

// Complete always returns an error.
func (Failing) Complete(context.Context, Request) (Response, error) {
	return Response{}, errors.New("forced failure (LLM_MODE=fail)")
}
