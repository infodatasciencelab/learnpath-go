package web_test

import (
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	learnpath "github.com/infodatasciencelab/learnpath-go"
	"github.com/infodatasciencelab/learnpath-go/internal/agent"
	"github.com/infodatasciencelab/learnpath-go/internal/coach"
	"github.com/infodatasciencelab/learnpath-go/internal/llm"
	"github.com/infodatasciencelab/learnpath-go/internal/llm/llmtest"
)

type coachingResp struct {
	SkillID  int       `json:"skill_id"`
	Name     string    `json:"name"`
	Target   int       `json:"target"`
	Analogy  string    `json:"analogy"`
	Pitfalls [2]string `json:"pitfalls"`
	Exercise string    `json:"first_exercise"`
	Source   string    `json:"source"`
	Note     string    `json:"note"`
}

type coachedPathResp struct {
	Steps []struct {
		SkillID  int           `json:"skill_id"`
		Coaching *coachingResp `json:"coaching"`
	} `json:"steps"`
}

// coachingOf returns the coaching the path shows for a skill, or nil.
func coachingOf(t *testing.T, p coachedPathResp, skillID int) *coachingResp {
	t.Helper()
	for _, st := range p.Steps {
		if st.SkillID == skillID {
			return st.Coaching
		}
	}
	t.Fatalf("skill %d is not in the path", skillID)
	return nil
}

// Each case runs on a fresh server with user 1 (Python at level 4, 8 years)
// and the coach's model off, so every answer is the fallback text.
func TestCoachAPI(t *testing.T) {
	d, err := learnpath.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	python := request{"PUT", "/api/users/1/skills/75", `{"level": 4, "years": 8}`}
	stackGo := request{"PUT", "/api/users/1/goal", `{"kind": "stack", "skill_id": 52}`}
	stackDocker := request{"PUT", "/api/users/1/goal", `{"kind": "stack", "skill_id": 13}`}
	role := request{"PUT", "/api/users/1/goal", `{"kind": "role", "role_id": "backend-go"}`}
	build := request{"POST", "/api/users/1/path", ""}
	coachGo := request{"POST", "/api/users/1/path/steps/52/coach", ""}
	doneGo := request{"POST", "/api/users/1/path/steps/52/done", ""}
	fallbackGo := coach.Fallback(coach.Input{Skill: "Golang", Target: 3, Strongest: coach.Strength{Name: "Python"}})

	tests := []struct {
		name       string
		setup      []request
		call       request
		wantStatus int
		wantErr    string
		want       *coachingResp
		wantShown  bool // after the call, GET path shows coaching for Golang
	}{
		{name: "coaching a todo step stores the fallback and says why",
			setup: []request{python, stackGo, build}, call: coachGo, wantStatus: 200,
			want: &coachingResp{SkillID: 52, Name: "Golang", Target: 3, Analogy: fallbackGo.Analogy, Pitfalls: fallbackGo.Pitfalls,
				Exercise: fallbackGo.Exercise, Source: "fallback", Note: "the model is off"},
			wantShown: true},
		{name: "coaching is hidden once the step's target changes",
			setup: []request{python, stackGo, build, coachGo, role}, call: build, wantStatus: 200, wantShown: false},
		{name: "a done step keeps its coaching",
			setup: []request{python, stackGo, build, coachGo}, call: doneGo, wantStatus: 200, wantShown: true},
		{name: "a done step cannot be coached", setup: []request{stackGo, build, doneGo}, call: coachGo,
			wantStatus: 409, wantErr: "skill 52 is done: only a todo step can be coached"},
		{name: "an obsolete step cannot be coached", setup: []request{stackGo, build, stackDocker, build}, call: coachGo,
			wantStatus: 409, wantErr: "skill 52 is obsolete: only a todo step can be coached"},
		{name: "a skill that is not in the path", setup: []request{stackDocker, build}, call: coachGo,
			wantStatus: 404, wantErr: "step for skill 52: not found"},
		{name: "a skill that does not exist", call: request{"POST", "/api/users/1/path/steps/999999/coach", ""},
			wantStatus: 404, wantErr: "skill 999999 does not exist"},
		{name: "a bad skill id", call: request{"POST", "/api/users/1/path/steps/x/coach", ""},
			wantStatus: 400, wantErr: `skill id "x" is not a number`},
		{name: "a missing user", call: request{"POST", "/api/users/99/path/steps/52/coach", ""},
			wantStatus: 404, wantErr: "user 99: not found"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := newServer(t, d)
			for _, r := range tt.setup {
				if resp := do(t, srv, r); resp.StatusCode >= 300 {
					t.Fatalf("setup %s %s: status %d", r.method, r.path, resp.StatusCode)
				}
			}
			resp := do(t, srv, tt.call)
			if resp.StatusCode != tt.wantStatus {
				t.Fatalf("%s %s: status %d, want %d", tt.call.method, tt.call.path, resp.StatusCode, tt.wantStatus)
			}
			if tt.wantErr != "" {
				var got errorResp
				decodeBody(t, resp, &got)
				if !strings.Contains(got.Error, tt.wantErr) {
					t.Errorf("error = %q, want it to contain %q", got.Error, tt.wantErr)
				}
				return
			}
			if tt.want != nil {
				var got coachingResp
				decodeBody(t, resp, &got)
				if !reflect.DeepEqual(got, *tt.want) {
					t.Errorf("coaching = %+v\nwant       %+v", got, *tt.want)
				}
			} else {
				resp.Body.Close()
			}
			var p coachedPathResp
			decodeBody(t, do(t, srv, request{"GET", "/api/users/1/path", ""}), &p)
			if c := coachingOf(t, p, 52); (c != nil) != tt.wantShown {
				t.Errorf("path shows coaching %+v for Golang, want shown: %v", c, tt.wantShown)
			} else if c != nil && (c.Source != "fallback" || c.Note != "") {
				t.Errorf("path coaching = %+v, want source fallback and no note", c)
			}
		})
	}
}

// TestCoachWithScriptedModel runs the route with a scripted model: the answer
// carries source "llm" and the model was told about the user's strongest skill.
func TestCoachWithScriptedModel(t *testing.T) {
	d, err := learnpath.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	script := llmtest.NewScript(llmtest.ToolUse("t1", "submit_coaching",
		`{"analogy": "Go packages work like Python modules.", "pitfalls": ["Ignoring errors.", "Expecting exceptions."], "first_exercise": "Write a CLI."}`))
	srv := newServerFull(t, d, agent.New(nil, d.Graph), coach.New(llm.NewGuard(script, time.Second)))
	for _, r := range []request{
		{"PUT", "/api/users/1/skills/75", `{"level": 4, "years": 8}`},
		{"PUT", "/api/users/1/skills/13", `{"level": 4, "years": 2}`}, // Docker: same level, fewer years
		{"PUT", "/api/users/1/goal", `{"kind": "stack", "skill_id": 52}`},
		{"POST", "/api/users/1/path", ""},
	} {
		if resp := do(t, srv, r); resp.StatusCode != 200 {
			t.Fatalf("setup %s %s: status %d", r.method, r.path, resp.StatusCode)
		}
	}
	var got coachingResp
	decodeBody(t, do(t, srv, request{"POST", "/api/users/1/path/steps/52/coach", ""}), &got)
	if got.Source != "llm" || got.Note != "" || got.Analogy != "Go packages work like Python modules." {
		t.Errorf("coaching = %+v, want the model's answer with source llm", got)
	}
	reqs := script.Requests()
	if len(reqs) != 1 {
		t.Fatalf("model calls = %d, want 1", len(reqs))
	}
	msg := reqs[0].Messages[0].Content[0].Text
	for _, want := range []string{"learn Golang", "to level 3 (working)", "Strongest skill: Python, level 4 (advanced), 8 years", "working knowledge of Golang"} {
		if !strings.Contains(msg, want) {
			t.Errorf("message %q lacks %q", msg, want)
		}
	}
}

// TestCoachPage posts the form and follows the redirect to the path page,
// which shows the coaching and its source.
func TestCoachPage(t *testing.T) {
	d, err := learnpath.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	srv := newServer(t, d)
	for _, r := range []request{
		{"PUT", "/api/users/1/skills/75", `{"level": 4, "years": 8}`},
		{"PUT", "/api/users/1/goal", `{"kind": "stack", "skill_id": 52}`},
		{"POST", "/api/users/1/path", ""},
	} {
		if resp := do(t, srv, r); resp.StatusCode != 200 {
			t.Fatalf("setup %s %s: status %d", r.method, r.path, resp.StatusCode)
		}
	}
	page := readAll(t, do(t, srv, request{"GET", "/users/1/path", ""}))
	if !strings.Contains(page, `action="/users/1/path/steps/52/coach"`) || !strings.Contains(page, "Coach me") {
		t.Fatalf("path page has no coach button:\n%s", page)
	}

	req, err := http.NewRequest("POST", srv.URL+"/users/1/path/steps/52/coach", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := noRedirect(srv.Client()).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/users/1/path#step-52" {
		t.Fatalf("POST coach form: status %d, Location %q; want 303 to /users/1/path#step-52", resp.StatusCode, resp.Header.Get("Location"))
	}
	page = readAll(t, do(t, srv, request{"GET", "/users/1/path", ""}))
	want := coach.Fallback(coach.Input{Skill: "Golang", Target: 3, Strongest: coach.Strength{Name: "Python"}})
	for _, s := range []string{"Analogy:", want.Pitfalls[1], "First exercise:", "Coaching source: fallback", "Coach again"} {
		if !strings.Contains(page, s) {
			t.Errorf("path page lacks %q", s)
		}
	}
}
