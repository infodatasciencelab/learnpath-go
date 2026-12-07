// Package llmtest provides a scripted Advisor for tests: it replays canned
// responses in order and records every request, so a tool loop can be tested
// without a network.
package llmtest

import (
	"context"
	"encoding/json"
	"errors"
	"sync"

	"github.com/infodatasciencelab/learnpath-go/internal/llm"
)

// Step is one scripted reply: a response, or an error.
type Step struct {
	Response llm.Response
	Err      error
}

// Script replays its steps in order. A call past the end is an error.
type Script struct {
	mu       sync.Mutex
	steps    []Step
	requests []llm.Request
}

// NewScript returns a Script that replays steps.
func NewScript(steps ...Step) *Script {
	return &Script{steps: steps}
}

// Complete returns the next scripted step and records the request.
func (s *Script) Complete(ctx context.Context, req llm.Request) (llm.Response, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.requests = append(s.requests, req)
	if err := ctx.Err(); err != nil {
		return llm.Response{}, err
	}
	if len(s.steps) == 0 {
		return llm.Response{}, errors.New("script exhausted")
	}
	st := s.steps[0]
	s.steps = s.steps[1:]
	return st.Response, st.Err
}

// Requests returns the requests seen so far.
func (s *Script) Requests() []llm.Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]llm.Request(nil), s.requests...)
}

// ToolUse builds a response that calls one tool with inputJSON as its input.
func ToolUse(id, name, inputJSON string) Step {
	return Step{Response: llm.Response{
		StopReason: llm.StopToolUse,
		Content:    []llm.Block{{Type: llm.BlockToolUse, ID: id, Name: name, Input: json.RawMessage(inputJSON)}},
	}}
}

// Text builds a response that ends the turn with text.
func Text(text string) Step {
	return Step{Response: llm.Response{
		StopReason: llm.StopEndTurn,
		Content:    []llm.Block{{Type: llm.BlockText, Text: text}},
	}}
}
