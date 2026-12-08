package llm

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/anthropics/anthropic-sdk-go"
	"github.com/anthropics/anthropic-sdk-go/option"
)

// Model is the model the live Advisor uses.
const Model = "claude-haiku-5-5"

// Anthropic is the live Advisor: the official Go SDK, with low retries. The
// Guard adds the per-call deadline, so the wall-clock limit is the Guard's
// timeout times (retries + 1) at most.
type Anthropic struct {
	client anthropic.Client
	model  string
}

// NewAnthropic returns a live Advisor. Extra options (such as a base URL in
// tests) are applied after the defaults.
func NewAnthropic(apiKey string, opts ...option.RequestOption) *Anthropic {
	all := append([]option.RequestOption{option.WithAPIKey(apiKey), option.WithMaxRetries(1)}, opts...)
	return &Anthropic{client: anthropic.NewClient(all...), model: Model}
}

// Complete sends one Messages API request. tool_choice is left at its
// default (auto) and there is no assistant prefill. Thinking is left at the
// model's default (adaptive on Claude Haiku 5.5); thinking blocks are mapped
// both ways unchanged, so the caller can send them back.
func (a *Anthropic) Complete(ctx context.Context, req Request) (Response, error) {
	params := anthropic.MessageNewParams{
		Model:     anthropic.Model(a.model),
		MaxTokens: int64(req.MaxTokens),
	}
	if req.System != "" {
		params.System = []anthropic.TextBlockParam{{Text: req.System}}
	}
	for _, t := range req.Tools {
		tp := anthropic.ToolParam{
			Name:        t.Name,
			Description: anthropic.String(t.Description),
			InputSchema: anthropic.ToolInputSchemaParam{Properties: t.Properties, Required: t.Required},
		}
		params.Tools = append(params.Tools, anthropic.ToolUnionParam{OfTool: &tp})
	}
	for _, m := range req.Messages {
		mp, err := toParam(m)
		if err != nil {
			return Response{}, err
		}
		params.Messages = append(params.Messages, mp)
	}

	msg, err := a.client.Messages.New(ctx, params)
	if err != nil {
		return Response{}, fmt.Errorf("messages api: %w", err)
	}
	out := Response{StopReason: string(msg.StopReason)}
	for _, b := range msg.Content {
		switch v := b.AsAny().(type) {
		case anthropic.TextBlock:
			out.Content = append(out.Content, Block{Type: BlockText, Text: v.Text})
		case anthropic.ToolUseBlock:
			out.Content = append(out.Content, Block{Type: BlockToolUse, ID: v.ID, Name: v.Name, Input: v.Input})
		case anthropic.ThinkingBlock:
			out.Content = append(out.Content, Block{Type: BlockThinking, Thinking: v.Thinking, Signature: v.Signature})
		case anthropic.RedactedThinkingBlock:
			out.Content = append(out.Content, Block{Type: BlockRedactedThinking, Data: v.Data})
		default:
			// Kept with its type so the Guard rejects it.
			out.Content = append(out.Content, Block{Type: b.Type})
		}
	}
	return out, nil
}

func toParam(m Message) (anthropic.MessageParam, error) {
	blocks := make([]anthropic.ContentBlockParamUnion, 0, len(m.Content))
	for _, b := range m.Content {
		switch b.Type {
		case BlockText:
			blocks = append(blocks, anthropic.NewTextBlock(b.Text))
		case BlockToolUse:
			blocks = append(blocks, anthropic.NewToolUseBlock(b.ID, json.RawMessage(b.Input), b.Name))
		case BlockToolResult:
			blocks = append(blocks, anthropic.NewToolResultBlock(b.ToolUseID, b.Content, b.IsError))
		case BlockThinking:
			blocks = append(blocks, anthropic.NewThinkingBlock(b.Signature, b.Thinking))
		case BlockRedactedThinking:
			blocks = append(blocks, anthropic.NewRedactedThinkingBlock(b.Data))
		default:
			return anthropic.MessageParam{}, fmt.Errorf("cannot send block type %q", b.Type)
		}
	}
	switch m.Role {
	case RoleUser:
		return anthropic.NewUserMessage(blocks...), nil
	case RoleAssistant:
		return anthropic.NewAssistantMessage(blocks...), nil
	default:
		return anthropic.MessageParam{}, fmt.Errorf("unknown role %q", m.Role)
	}
}
