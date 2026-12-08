package agent_test

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	learnpath "github.com/infodatasciencelab/learnpath-go"
	"github.com/infodatasciencelab/learnpath-go/internal/agent"
	"github.com/infodatasciencelab/learnpath-go/internal/llm"
	"github.com/infodatasciencelab/learnpath-go/internal/llm/llmtest"
	"github.com/infodatasciencelab/learnpath-go/internal/skills"
)

func graph(t *testing.T) *skills.Graph {
	t.Helper()
	d, err := learnpath.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return d.Graph
}

func names(t *testing.T, g *skills.Graph, picks []agent.Pick) []string {
	t.Helper()
	out := []string{}
	for _, p := range picks {
		s, ok := g.Skill(p.SkillID)
		if !ok {
			t.Fatalf("pick %d is not a skill", p.SkillID)
		}
		out = append(out, s.Name)
	}
	return out
}

func TestKeywords(t *testing.T) {
	g := graph(t)
	tests := []struct {
		name    string
		project string
		want    []string // sorted by skill id
	}{
		{"names and aliases", "A REST API in Go with Postgres", []string{"PostgreSQL", "Golang", "API", "REST API"}},
		{"multi-word names", "CI with GitHub Actions and files on AWS S3", []string{"AWS", "AWS S3", "GitHub Actions"}},
		{"dotted names and punctuation", "A front end in Next.js. Served by Node.js, styled with Tailwind!", []string{"Node.js", "Next.js", "Tailwind"}},
		{"Java does not match JavaScript", "An enterprise service in Java", []string{"Java"}},
		{"symbols in names", "Ported from C# and .NET to C++", []string{"C++", "C#", ".NET"}},
		{"acronym expansion", "Answers questions with retrieval augmented generation", []string{"RAG"}},
		{"ordinary words do not match", "Rest of the team will go home; the design is ready", []string{"Golang", "Design"}},
		{"nothing named", "An app that keeps working offline and syncs later", []string{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := agent.Keywords(g, tt.project)
			if n := names(t, g, got); !reflect.DeepEqual(n, tt.want) {
				t.Errorf("Keywords(%q) = %v, want %v", tt.project, n, tt.want)
			}
			for _, p := range got {
				if p.Level != agent.FallbackLevel || !strings.Contains(p.Reason, "mentions") {
					t.Errorf("pick %+v: want level %d and a reason", p, agent.FallbackLevel)
				}
			}
		})
	}
}

// Each case replays a scripted conversation through the real Guard.
func TestPick(t *testing.T) {
	g := graph(t)
	const project = "A chat server in Go with Postgres"
	fallbackNames := names(t, g, agent.Keywords(g, project))
	valid := `{"skills": [{"skill_id": 14, "level": 3, "reason": "Stores messages."}, {"skill_id": 52, "level": 4, "reason": "The server is written in Go."}]}`
	search := llmtest.ToolUse("t1", "search_skills", `{"query": "postgres"}`)
	submit := func(id, input string) llmtest.Step { return llmtest.ToolUse(id, "submit_skills", input) }
	// after puts blocks (such as thinking) before a scripted step's content.
	after := func(st llmtest.Step, blocks ...llm.Block) llmtest.Step {
		st.Response.Content = append(blocks, st.Response.Content...)
		return st
	}
	thinking := func(text, sig string) llm.Block {
		return llm.Block{Type: llm.BlockThinking, Thinking: text, Signature: sig}
	}
	redacted := llm.Block{Type: llm.BlockRedactedThinking, Data: "opaque-data"}

	tests := []struct {
		name       string
		advisor    func() llm.Advisor // nil means the model is off
		steps      []llmtest.Step
		wantSource string
		wantNames  []string
		wantNote   string
		// checks on the requests the model received
		wantCalls      int
		wantToolResult string // substring of the last tool_result sent
		wantToolError  bool
	}{
		{name: "search, details, then a valid submission",
			steps:      []llmtest.Step{search, llmtest.ToolUse("t2", "skill_details", `{"skill_id": 14}`), submit("t3", valid)},
			wantSource: agent.SourceLLM, wantNames: []string{"PostgreSQL", "Golang"},
			wantCalls: 3, wantToolResult: `"name":"PostgreSQL","parent":{"id":92,"name":"SQL"}`},
		{name: "thinking blocks go back unchanged, then a valid submission",
			steps: []llmtest.Step{
				after(search, thinking("", "sig-1")),
				after(submit("t2", valid), thinking("a summary", "sig-2"))},
			wantSource: agent.SourceLLM, wantNames: []string{"PostgreSQL", "Golang"},
			wantCalls: 2, wantToolResult: `"name":"PostgreSQL"`},
		{name: "redacted thinking goes back unchanged, then a valid submission",
			steps: []llmtest.Step{
				after(search, redacted, thinking("", "sig-1")),
				submit("t2", valid)},
			wantSource: agent.SourceLLM, wantNames: []string{"PostgreSQL", "Golang"},
			wantCalls: 2, wantToolResult: `"name":"PostgreSQL"`},
		{name: "an invalid submission is sent back once with its errors",
			steps: []llmtest.Step{
				submit("t1", `{"skills": [{"skill_id": 999999, "level": 9, "reason": ""}]}`),
				submit("t2", valid)},
			wantSource: agent.SourceLLM, wantNames: []string{"PostgreSQL", "Golang"},
			wantCalls: 2, wantToolResult: "skill_id 999999 does not exist", wantToolError: true},
		{name: "an invalid submission twice falls back",
			steps: []llmtest.Step{
				submit("t1", `{"skills": []}`),
				submit("t2", `{"skills": [{"skill_id": 52, "level": 3, "reason": "x"}, {"skill_id": 52, "level": 3, "reason": "x"}]}`)},
			wantSource: agent.SourceFallback, wantNames: fallbackNames, wantNote: "invalid twice: skills[1]: skill_id 52 is listed twice",
			wantCalls: 2},
		{name: "unknown fields in a submission are rejected",
			steps:      []llmtest.Step{submit("t1", `{"skills": [{"skill_id": 52, "level": 3, "reason": "x", "extra": 1}]}`), submit("t2", valid)},
			wantSource: agent.SourceLLM, wantNames: []string{"PostgreSQL", "Golang"},
			wantCalls: 2, wantToolResult: "unknown field", wantToolError: true},
		{name: "an unknown tool gets an error result, then the loop goes on",
			steps:      []llmtest.Step{llmtest.ToolUse("t1", "delete_everything", `{}`), submit("t2", valid)},
			wantSource: agent.SourceLLM, wantNames: []string{"PostgreSQL", "Golang"},
			wantCalls: 2, wantToolResult: `unknown tool "delete_everything"`, wantToolError: true},
		{name: "bad tool input gets an error result",
			steps:      []llmtest.Step{llmtest.ToolUse("t1", "skill_details", `{"skill_id": "fourteen"}`), submit("t2", valid)},
			wantSource: agent.SourceLLM, wantNames: []string{"PostgreSQL", "Golang"},
			wantCalls: 2, wantToolResult: "invalid input for skill_details", wantToolError: true},
		{name: "a search with no match returns a hint",
			steps:      []llmtest.Step{llmtest.ToolUse("t1", "search_skills", `{"query": "kafka"}`), submit("t2", valid)},
			wantSource: agent.SourceLLM, wantNames: []string{"PostgreSQL", "Golang"},
			wantCalls: 2, wantToolResult: `"skills":[]`},
		{name: "the model ends its turn without submitting",
			steps:      []llmtest.Step{llmtest.Text("You need Go and Postgres.")},
			wantSource: agent.SourceFallback, wantNames: fallbackNames, wantNote: "stopped without submitting", wantCalls: 1},
		{name: "the model call fails",
			steps:      []llmtest.Step{{Err: errors.New("503 overloaded")}},
			wantSource: agent.SourceFallback, wantNames: fallbackNames, wantNote: "model call failed: 503 overloaded", wantCalls: 1},
		{name: "a refusal falls back",
			steps:      []llmtest.Step{{Response: llm.Response{StopReason: llm.StopRefusal}}},
			wantSource: agent.SourceFallback, wantNames: fallbackNames, wantNote: "model refused", wantCalls: 1},
		{name: "hitting max_tokens falls back",
			steps:      []llmtest.Step{{Response: llm.Response{StopReason: llm.StopMaxTokens}}},
			wantSource: agent.SourceFallback, wantNames: fallbackNames, wantNote: "token limit", wantCalls: 1},
		{name: "too many turns falls back",
			steps:      []llmtest.Step{search, search, search, search, search, search, search, search, submit("t9", valid)},
			wantSource: agent.SourceFallback, wantNames: fallbackNames, wantNote: "no valid submission after 8 turns", wantCalls: 8},
		{name: "LLM_MODE=fail falls back", advisor: func() llm.Advisor { return llm.Failing{} },
			wantSource: agent.SourceFallback, wantNames: fallbackNames, wantNote: "LLM_MODE=fail", wantCalls: 1},
		{name: "the model is off", advisor: func() llm.Advisor { return nil },
			wantSource: agent.SourceFallback, wantNames: fallbackNames, wantNote: "LLM_MODE=off"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			script := llmtest.NewScript(tt.steps...)
			var adv llm.Advisor = llm.NewGuard(script, time.Second)
			if tt.advisor != nil {
				if inner := tt.advisor(); inner != nil {
					adv = llm.NewGuard(inner, time.Second)
				} else {
					adv = nil
				}
			}
			res := agent.New(adv, g).Pick(context.Background(), project)

			if res.Source != tt.wantSource {
				t.Errorf("Source = %q, want %q (note %q)", res.Source, tt.wantSource, res.Note)
			}
			if n := names(t, g, res.Picks); !reflect.DeepEqual(n, tt.wantNames) {
				t.Errorf("picks = %v, want %v", n, tt.wantNames)
			}
			if !strings.Contains(res.Note, tt.wantNote) || (tt.wantNote == "" && res.Note != "") {
				t.Errorf("Note = %q, want it to contain %q", res.Note, tt.wantNote)
			}
			if tt.advisor != nil {
				if res.Turns != tt.wantCalls {
					t.Errorf("Turns = %d, want %d", res.Turns, tt.wantCalls)
				}
				return
			}
			reqs := script.Requests()
			if len(reqs) != tt.wantCalls {
				t.Fatalf("model calls = %d, want %d", len(reqs), tt.wantCalls)
			}
			if res.Turns != tt.wantCalls {
				t.Errorf("Turns = %d, want %d", res.Turns, tt.wantCalls)
			}
			// Messages run: project, response 0, results 0, response 1, ...
			// Every response goes back exactly as it came, thinking included.
			for k := 0; k+1 < len(reqs); k++ {
				if got := reqs[k+1].Messages[1+2*k]; got.Role != llm.RoleAssistant || !reflect.DeepEqual(got.Content, tt.steps[k].Response.Content) {
					t.Errorf("request %d sent back response %d as %+v, want it unchanged: %+v", k+1, k, got, tt.steps[k].Response.Content)
				}
			}
			first := reqs[0]
			if first.System == "" || len(first.Tools) != 3 || !strings.Contains(first.Messages[0].Content[0].Text, project) {
				t.Errorf("first request lacks the system prompt, the 3 tools or the project: %+v", first)
			}
			if tt.wantToolResult != "" {
				last := reqs[len(reqs)-1]
				msg := last.Messages[len(last.Messages)-1]
				res := msg.Content[len(msg.Content)-1]
				if msg.Role != llm.RoleUser || res.Type != llm.BlockToolResult ||
					!strings.Contains(res.Content, tt.wantToolResult) || res.IsError != tt.wantToolError {
					t.Errorf("last tool_result = %+v, want content containing %q and is_error %v", res, tt.wantToolResult, tt.wantToolError)
				}
			}
		})
	}
}
