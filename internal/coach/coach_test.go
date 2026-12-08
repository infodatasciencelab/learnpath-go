package coach_test

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	learnpath "github.com/infodatasciencelab/learnpath-go"
	"github.com/infodatasciencelab/learnpath-go/internal/coach"
	"github.com/infodatasciencelab/learnpath-go/internal/llm"
	"github.com/infodatasciencelab/learnpath-go/internal/llm/llmtest"
)

func input() coach.Input {
	return coach.Input{Skill: "Golang", From: 0, Target: 4, Goal: "role: Backend Go developer",
		Strongest: coach.Strength{Name: "Python", Level: 4, Years: 8}}
}

func TestCheck(t *testing.T) {
	long := func(n int) string { return strings.Repeat("a", n) }
	tests := []struct {
		name      string
		input     string
		strongest string
		want      *coach.Advice
		wantProb  string
	}{
		{name: "valid, trimmed", strongest: "Python",
			input: `{"analogy": " Like Python, but typed. ", "pitfalls": ["Ignoring errors.", "Using goroutines everywhere."], "first_exercise": "Write a CLI."}`,
			want:  &coach.Advice{Analogy: "Like Python, but typed.", Pitfalls: [2]string{"Ignoring errors.", "Using goroutines everywhere."}, Exercise: "Write a CLI."}},
		{name: "the analogy names the strongest skill in any case", strongest: "Python",
			input: `{"analogy": "python habits help", "pitfalls": ["a", "b"], "first_exercise": "x"}`,
			want:  &coach.Advice{Analogy: "python habits help", Pitfalls: [2]string{"a", "b"}, Exercise: "x"}},
		{name: "without a strongest skill any analogy goes", strongest: "",
			input: `{"analogy": "Like cooking.", "pitfalls": ["a", "b"], "first_exercise": "x"}`,
			want:  &coach.Advice{Analogy: "Like cooking.", Pitfalls: [2]string{"a", "b"}, Exercise: "x"}},
		{name: "limits are characters, not bytes", strongest: "",
			input: `{"analogy": "` + strings.Repeat("é", coach.MaxAnalogyLen) + `", "pitfalls": ["a", "b"], "first_exercise": "x"}`,
			want:  &coach.Advice{Analogy: strings.Repeat("é", coach.MaxAnalogyLen), Pitfalls: [2]string{"a", "b"}, Exercise: "x"}},
		{name: "analogy without the strongest skill", strongest: "Python",
			input:    `{"analogy": "Like Java.", "pitfalls": ["a", "b"], "first_exercise": "x"}`,
			wantProb: `analogy must name the strongest skill, "Python"`},
		{name: "analogy too long", strongest: "",
			input:    `{"analogy": "` + long(coach.MaxAnalogyLen+1) + `", "pitfalls": ["a", "b"], "first_exercise": "x"}`,
			wantProb: "analogy must be 1 to 300 characters, not 301: rewrite it at about two thirds of the limit"},
		{name: "analogy blank", strongest: "",
			input:    `{"analogy": "  ", "pitfalls": ["a", "b"], "first_exercise": "x"}`,
			wantProb: "analogy must be 1 to 300 characters, not 0"},
		{name: "analogy missing", strongest: "",
			input:    `{"pitfalls": ["a", "b"], "first_exercise": "x"}`,
			wantProb: "analogy is missing"},
		{name: "one pitfall", strongest: "",
			input:    `{"analogy": "a", "pitfalls": ["a"], "first_exercise": "x"}`,
			wantProb: "pitfalls must have exactly 2 items, not 1"},
		{name: "three pitfalls", strongest: "",
			input:    `{"analogy": "a", "pitfalls": ["a", "b", "c"], "first_exercise": "x"}`,
			wantProb: "pitfalls must have exactly 2 items, not 3"},
		{name: "pitfall too long", strongest: "",
			input:    `{"analogy": "a", "pitfalls": ["a", "` + long(coach.MaxPitfallLen+1) + `"], "first_exercise": "x"}`,
			wantProb: "pitfalls[1] must be 1 to 200 characters, not 201"},
		{name: "the same pitfall twice", strongest: "",
			input:    `{"analogy": "a", "pitfalls": ["Same thing.", "same thing."], "first_exercise": "x"}`,
			wantProb: "the two pitfalls must be different"},
		{name: "exercise too long", strongest: "",
			input:    `{"analogy": "a", "pitfalls": ["a", "b"], "first_exercise": "` + long(coach.MaxExerciseLen+1) + `"}`,
			wantProb: "first_exercise must be 1 to 300 characters, not 301"},
		{name: "unknown field", strongest: "",
			input:    `{"analogy": "a", "pitfalls": ["a", "b"], "first_exercise": "x", "extra": 1}`,
			wantProb: "unknown field"},
		{name: "every problem is listed", strongest: "Python",
			input:    `{"analogy": "", "pitfalls": [], "first_exercise": ""}`,
			wantProb: "analogy must be 1 to 300 characters, not 0; pitfalls must have exactly 2 items, not 0; first_exercise must be 1 to 300 characters, not 0"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, problems := coach.Check(json.RawMessage(tt.input), tt.strongest)
			if tt.want != nil {
				if len(problems) > 0 || !reflect.DeepEqual(got, *tt.want) {
					t.Errorf("Check = %+v, %v; want %+v and no problems", got, problems, *tt.want)
				}
				return
			}
			if all := strings.Join(problems, "; "); !strings.Contains(all, tt.wantProb) {
				t.Errorf("problems = %q, want them to contain %q", all, tt.wantProb)
			}
		})
	}
}

// Each case replays a scripted conversation through the real Guard.
func TestAdvise(t *testing.T) {
	valid := `{"analogy": "Go is Python with types checked before it runs.", "pitfalls": ["Ignoring returned errors.", "Expecting classes and inheritance."], "first_exercise": "Write a small HTTP service."}`
	validAdvice := coach.Advice{Analogy: "Go is Python with types checked before it runs.",
		Pitfalls: [2]string{"Ignoring returned errors.", "Expecting classes and inheritance."}, Exercise: "Write a small HTTP service."}
	submit := func(id, in string) llmtest.Step { return llmtest.ToolUse(id, "submit_coaching", in) }
	withThinking := func(st llmtest.Step, b llm.Block) llmtest.Step {
		st.Response.Content = append([]llm.Block{b}, st.Response.Content...)
		return st
	}
	fallback := coach.Fallback(input())

	tests := []struct {
		name         string
		off          bool
		steps        []llmtest.Step
		wantSource   string
		wantAdvice   coach.Advice
		wantNote     string
		wantCalls    int
		wantSentBack string // substring of the tool_result sent with the second call
	}{
		{name: "a valid answer", steps: []llmtest.Step{submit("t1", valid)},
			wantSource: coach.SourceLLM, wantAdvice: validAdvice, wantCalls: 1},
		{name: "an invalid answer is sent back once, then fixed",
			steps:      []llmtest.Step{submit("t1", `{"analogy": "Like Java.", "pitfalls": ["a"], "first_exercise": "x"}`), submit("t2", valid)},
			wantSource: coach.SourceLLM, wantAdvice: validAdvice, wantCalls: 2,
			wantSentBack: `analogy must name the strongest skill, "Python"`},
		{name: "invalid twice falls back",
			steps:      []llmtest.Step{submit("t1", `{}`), submit("t2", `{"analogy": "Python", "pitfalls": ["a", "a"], "first_exercise": "x"}`)},
			wantSource: coach.SourceFallback, wantAdvice: fallback, wantNote: "invalid twice: the two pitfalls must be different", wantCalls: 2},
		{name: "an unknown tool gets an error, then a valid answer",
			steps:      []llmtest.Step{llmtest.ToolUse("t1", "search_skills", `{"query": "go"}`), submit("t2", valid)},
			wantSource: coach.SourceLLM, wantAdvice: validAdvice, wantCalls: 2, wantSentBack: `unknown tool "search_skills"`},
		{name: "thinking blocks go back unchanged",
			steps: []llmtest.Step{
				withThinking(submit("t1", `{}`), llm.Block{Type: llm.BlockThinking, Signature: "sig-1"}),
				withThinking(submit("t2", valid), llm.Block{Type: llm.BlockRedactedThinking, Data: "opaque"})},
			wantSource: coach.SourceLLM, wantAdvice: validAdvice, wantCalls: 2, wantSentBack: "analogy is missing"},
		{name: "text instead of a tool call falls back", steps: []llmtest.Step{llmtest.Text("Learn Go.")},
			wantSource: coach.SourceFallback, wantAdvice: fallback, wantNote: "stopped without submitting", wantCalls: 1},
		{name: "a failed call falls back", steps: []llmtest.Step{{Err: errors.New("503 overloaded")}},
			wantSource: coach.SourceFallback, wantAdvice: fallback, wantNote: "model call failed: 503 overloaded", wantCalls: 1},
		{name: "a refusal falls back", steps: []llmtest.Step{{Response: llm.Response{StopReason: llm.StopRefusal}}},
			wantSource: coach.SourceFallback, wantAdvice: fallback, wantNote: "model refused", wantCalls: 1},
		{name: "the model is off", off: true,
			wantSource: coach.SourceFallback, wantAdvice: fallback, wantNote: "the model is off", wantCalls: 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			script := llmtest.NewScript(tt.steps...)
			c := coach.New(llm.NewGuard(script, time.Second))
			if tt.off {
				c = coach.New(nil)
			}
			res := c.Advise(context.Background(), input())
			if res.Source != tt.wantSource || res.Advice != tt.wantAdvice || res.Turns != tt.wantCalls {
				t.Errorf("Advise = %+v\nwant source %q, advice %+v, %d turns", res, tt.wantSource, tt.wantAdvice, tt.wantCalls)
			}
			if !strings.Contains(res.Note, tt.wantNote) || (tt.wantNote == "" && res.Note != "") {
				t.Errorf("Note = %q, want it to contain %q", res.Note, tt.wantNote)
			}
			reqs := script.Requests()
			if len(reqs) != tt.wantCalls {
				t.Fatalf("model calls = %d, want %d", len(reqs), tt.wantCalls)
			}
			if tt.wantCalls == 0 {
				return
			}
			first := reqs[0].Messages[0].Content[0].Text
			for _, want := range []string{"learn Golang", "level 4 (advanced)", "Strongest skill: Python, level 4 (advanced), 8 years", "Backend Go developer"} {
				if !strings.Contains(first, want) {
					t.Errorf("first message %q lacks %q", first, want)
				}
			}
			if sys := reqs[0].System; !strings.Contains(sys, "the hard limit is 300") || !strings.Contains(sys, "the hard limit is 200") || !strings.Contains(sys, "exactly two") {
				t.Errorf("system prompt does not state the limits: %q", reqs[0].System)
			}
			if len(reqs) == 2 {
				sent := reqs[1].Messages
				if !reflect.DeepEqual(sent[1].Content, tt.steps[0].Response.Content) {
					t.Errorf("first answer sent back as %+v, want it unchanged", sent[1].Content)
				}
				last := sent[len(sent)-1].Content
				if !strings.Contains(last[len(last)-1].Content, tt.wantSentBack) || !last[len(last)-1].IsError {
					t.Errorf("tool_result = %+v, want an error containing %q", last[len(last)-1], tt.wantSentBack)
				}
			}
		})
	}
}

// The fallback must pass the same checks as the model, for every skill.
func TestFallbackFitsTheLimits(t *testing.T) {
	d, err := learnpath.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	longest := ""
	for _, s := range d.Graph.All() {
		if len(s.Name) > len(longest) {
			longest = s.Name
		}
	}
	for _, strongest := range []string{"", longest} {
		for _, s := range d.Graph.All() {
			in := coach.Input{Skill: s.Name, Target: 5, Strongest: coach.Strength{Name: strongest, Level: 5}}
			adv := coach.Fallback(in)
			raw, err := json.Marshal(map[string]any{"analogy": adv.Analogy, "pitfalls": adv.Pitfalls, "first_exercise": adv.Exercise})
			if err != nil {
				t.Fatal(err)
			}
			if _, problems := coach.Check(raw, strongest); len(problems) > 0 {
				t.Errorf("fallback for %q (strongest %q): %v", s.Name, strongest, problems)
			}
		}
	}
}
