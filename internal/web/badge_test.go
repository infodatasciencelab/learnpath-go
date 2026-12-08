package web_test

import (
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	learnpath "github.com/infodatasciencelab/learnpath-go"
	"github.com/infodatasciencelab/learnpath-go/internal/agent"
	"github.com/infodatasciencelab/learnpath-go/internal/coach"
	"github.com/infodatasciencelab/learnpath-go/internal/llm"
	"github.com/infodatasciencelab/learnpath-go/internal/llm/llmtest"
	"github.com/infodatasciencelab/learnpath-go/internal/web"
)

// Each case starts a server in one mode and renders every kind of page: the
// badge shows the mode's text and colour class, and rendering never calls the
// model (the script has no answers and must see no requests).
func TestAIBadge(t *testing.T) {
	d, err := learnpath.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	tests := []struct {
		mode      web.AIMode
		wantClass string
		wantText  string
	}{
		{mode: web.AILive, wantClass: "ai-live", wantText: "AI: live"},
		{mode: web.AIOff, wantClass: "ai-off", wantText: "AI: off"},
		{mode: web.AIOffNoKey, wantClass: "ai-off", wantText: "AI: off (no API key)"},
		{mode: web.AIFail, wantClass: "ai-fail", wantText: "AI: fail (simulated failure)"},
	}
	for _, tt := range tests {
		t.Run(string(tt.mode), func(t *testing.T) {
			script := llmtest.NewScript()
			adv := llm.NewGuard(script, time.Second)
			srv := newServerMode(t, d, agent.New(adv, d.Graph), coach.New(adv), tt.mode)
			want := `class="ai-badge ` + tt.wantClass + `"`
			for _, path := range []string{"/", "/users/1", "/users/1/gap", "/users/1/path", "/users/99"} {
				page := readAll(t, do(t, srv, request{"GET", path, ""}))
				i := strings.Index(page, want)
				if i < 0 {
					t.Fatalf("GET %s: no badge with %s:\n%s", path, want, page)
				}
				if !strings.Contains(page[i:], ">"+tt.wantText+"</span>") {
					t.Errorf("GET %s: badge text is not %q", path, tt.wantText)
				}
				if n := strings.Count(page, `class="ai-badge`); n != 1 {
					t.Errorf("GET %s: %d badges, want 1", path, n)
				}
			}
			if n := len(script.Requests()); n != 0 {
				t.Errorf("rendering the pages made %d model calls, want 0", n)
			}
		})
	}
}

func TestUnknownAIMode(t *testing.T) {
	d, err := learnpath.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	if _, err := web.New(nil, d.Graph, d.Roles, agent.New(nil, d.Graph), coach.New(nil), "on", logger); err == nil {
		t.Error(`web.New with mode "on" succeeded, want an error`)
	}
}

const (
	tagLLM      = `<span class="tag tag-llm">by Claude</span>`
	tagFallback = `<span class="tag tag-fallback">fallback, no AI</span>`
)

// Each case runs on a fresh server with user 1, sets up picked skills or a
// coached step through the API, then checks the page shows the source's tag
// and not the other one.
func TestSourceTags(t *testing.T) {
	d, err := learnpath.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	pickScript := func() web.SkillPicker {
		return agent.New(llm.NewGuard(llmtest.NewScript(llmtest.ToolUse("t1", "submit_skills",
			`{"skills": [{"skill_id": 13, "level": 3, "reason": "Services run in containers."}]}`)), time.Second), d.Graph)
	}
	coachScript := func() web.Coacher {
		return coach.New(llm.NewGuard(llmtest.NewScript(llmtest.ToolUse("t1", "submit_coaching",
			`{"analogy": "Go packages work like Python modules.", "pitfalls": ["Ignoring errors.", "Expecting exceptions."], "first_exercise": "Write a CLI."}`)), time.Second))
	}
	picks := []request{
		{"PUT", "/api/users/1/goal", `{"kind": "project", "project": "A chat server in Go with Redis"}`}, // the fallback finds Golang and Redis
		{"POST", "/api/users/1/goal/skills", ""},
	}
	coached := []request{
		{"PUT", "/api/users/1/skills/75", `{"level": 4, "years": 8}`},
		{"PUT", "/api/users/1/goal", `{"kind": "stack", "skill_id": 52}`},
		{"POST", "/api/users/1/path", ""},
		{"POST", "/api/users/1/path/steps/52/coach", ""},
	}
	tests := []struct {
		name    string
		picker  func() web.SkillPicker
		coacher func() web.Coacher
		setup   []request
		page    string
		want    string
		notWant string
	}{
		{name: "picks by the model", picker: pickScript, coacher: func() web.Coacher { return coach.New(nil) },
			setup: picks, page: "/users/1", want: tagLLM, notWant: tagFallback},
		{name: "picks by the fallback", picker: func() web.SkillPicker { return agent.New(nil, d.Graph) }, coacher: func() web.Coacher { return coach.New(nil) },
			setup: picks, page: "/users/1", want: tagFallback, notWant: tagLLM},
		{name: "coaching by the model", picker: func() web.SkillPicker { return agent.New(nil, d.Graph) }, coacher: coachScript,
			setup: coached, page: "/users/1/path", want: tagLLM, notWant: tagFallback},
		{name: "coaching by the fallback", picker: func() web.SkillPicker { return agent.New(nil, d.Graph) }, coacher: func() web.Coacher { return coach.New(nil) },
			setup: coached, page: "/users/1/path", want: tagFallback, notWant: tagLLM},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := newServerFull(t, d, tt.picker(), tt.coacher())
			for _, r := range tt.setup {
				if resp := do(t, srv, r); resp.StatusCode != 200 {
					t.Fatalf("setup %s %s: status %d", r.method, r.path, resp.StatusCode)
				}
			}
			page := readAll(t, do(t, srv, request{"GET", tt.page, ""}))
			if !strings.Contains(page, tt.want) {
				t.Errorf("GET %s lacks %s:\n%s", tt.page, tt.want, page)
			}
			if strings.Contains(page, tt.notWant) {
				t.Errorf("GET %s shows %s", tt.page, tt.notWant)
			}
		})
	}
}
