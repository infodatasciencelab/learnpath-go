package web_test

import (
	"reflect"
	"strings"
	"testing"
	"time"

	learnpath "github.com/infodatasciencelab/learnpath-go"
	"github.com/infodatasciencelab/learnpath-go/internal/agent"
	"github.com/infodatasciencelab/learnpath-go/internal/llm"
	"github.com/infodatasciencelab/learnpath-go/internal/llm/llmtest"
)

type pickResp struct {
	SkillID   int    `json:"skill_id"`
	Name      string `json:"name"`
	Level     int    `json:"level"`
	LevelName string `json:"level_name"`
	Reason    string `json:"reason"`
	Source    string `json:"source"`
}

type pickResultResp struct {
	UserID int64      `json:"user_id"`
	Source string     `json:"source"`
	Note   string     `json:"note"`
	Skills []pickResp `json:"skills"`
}

// Each case runs on a fresh server with user 1 and no goal; the agent's model
// is off, so picks come from the keyword fallback.
func TestPickSkillsAPI(t *testing.T) {
	d, err := learnpath.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	setProject := request{"PUT", "/api/users/1/goal", `{"kind": "project", "project": "A chat server in Go with Redis"}`}
	pick := request{"POST", "/api/users/1/goal/skills", ""}
	fallbackPicks := []pickResp{ // sorted by skill id
		{SkillID: 19, Name: "Redis", Level: 3, LevelName: "working", Reason: `the project text mentions "Redis"`, Source: "fallback"},
		{SkillID: 52, Name: "Golang", Level: 3, LevelName: "working", Reason: `the project text mentions "go"`, Source: "fallback"},
	}

	tests := []struct {
		name        string
		setup       []request
		call        request
		wantStatus  int
		wantErr     string
		wantResult  *pickResultResp
		wantGoal    *goalResp // after the call, from GET /api/users/1
		wantMissing []string  // after the call, skill names in GET /api/users/1/gap
		wantNotice  string
	}{
		{name: "pick for a project uses the fallback and says why", setup: []request{setProject}, call: pick, wantStatus: 200,
			wantResult:  &pickResultResp{UserID: 1, Source: "fallback", Note: "the model is off (LLM_MODE=off)", Skills: fallbackPicks},
			wantGoal:    &goalResp{Kind: "project", Project: "A chat server in Go with Redis"},
			wantMissing: []string{"Redis", "Golang"}},
		{name: "before picking, the project gap is empty with a notice", setup: []request{setProject},
			call: request{"GET", "/api/users/1/gap", ""}, wantStatus: 200,
			wantMissing: []string{}, wantNotice: "the skills for a project goal are not picked yet"},
		{name: "a goal change clears the picks", setup: []request{setProject, pick, setProject},
			call: request{"GET", "/api/users/1/gap", ""}, wantStatus: 200,
			wantMissing: []string{}, wantNotice: "not picked yet"},
		{name: "pick without a goal", call: pick, wantStatus: 409, wantErr: "the goal is not a project"},
		{name: "pick with a role goal", setup: []request{{"PUT", "/api/users/1/goal", `{"kind": "role", "role_id": "backend-go"}`}},
			call: pick, wantStatus: 409, wantErr: "the goal is not a project"},
		{name: "pick for a missing user", call: request{"POST", "/api/users/99/goal/skills", ""}, wantStatus: 404, wantErr: "user 99: not found"},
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
				t.Fatalf("status %d, want %d", resp.StatusCode, tt.wantStatus)
			}
			if tt.wantErr != "" {
				var e errorResp
				decodeBody(t, resp, &e)
				if !strings.Contains(e.Error, tt.wantErr) {
					t.Errorf("error = %q, want %q", e.Error, tt.wantErr)
				}
				return
			}
			if tt.wantResult != nil {
				var got pickResultResp
				decodeBody(t, resp, &got)
				if !reflect.DeepEqual(&got, tt.wantResult) {
					t.Errorf("result = %+v\nwant     %+v", got, *tt.wantResult)
				}
			}
			if tt.wantGoal != nil {
				var p struct {
					Goal struct {
						goalResp
						Picks []pickResp `json:"picks"`
					} `json:"goal"`
				}
				decodeBody(t, do(t, srv, request{"GET", "/api/users/1", ""}), &p)
				if p.Goal.goalResp != *tt.wantGoal || !reflect.DeepEqual(p.Goal.Picks, fallbackPicks) {
					t.Errorf("profile goal = %+v, want %+v with the picks", p.Goal, *tt.wantGoal)
				}
			}
			if tt.wantMissing != nil {
				var g gapResp
				decodeBody(t, do(t, srv, request{"GET", "/api/users/1/gap", ""}), &g)
				got := []string{}
				for _, it := range g.Missing {
					got = append(got, it.Name)
				}
				if !reflect.DeepEqual(got, tt.wantMissing) || !strings.Contains(g.Notice, tt.wantNotice) {
					t.Errorf("gap = %v (notice %q), want %v (notice %q)", got, g.Notice, tt.wantMissing, tt.wantNotice)
				}
			}
		})
	}
}

// TestPickSkillsWithScriptedModel runs the API with an agent whose model is a
// scripted conversation: the answer carries source "llm" and drives the gap.
func TestPickSkillsWithScriptedModel(t *testing.T) {
	d, err := learnpath.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	script := llmtest.NewScript(
		llmtest.ToolUse("t1", "search_skills", `{"query": "containers"}`),
		llmtest.ToolUse("t2", "submit_skills", `{"skills": [
			{"skill_id": 13, "level": 3, "reason": "Services run in containers."},
			{"skill_id": 88, "level": 2, "reason": "An orchestrator runs the containers."}]}`),
	)
	srv := newServerWith(t, d, agent.New(llm.NewGuard(script, time.Second), d.Graph))
	for _, r := range []request{{"PUT", "/api/users/1/goal", `{"kind": "project", "project": "Small services in containers on an orchestrator"}`}} {
		if resp := do(t, srv, r); resp.StatusCode != 200 {
			t.Fatalf("setup: status %d", resp.StatusCode)
		}
	}
	var res pickResultResp
	decodeBody(t, do(t, srv, request{"POST", "/api/users/1/goal/skills", ""}), &res)
	if res.Source != "llm" || res.Note != "" || len(res.Skills) != 2 || res.Skills[1].Name != "Kubernetes" {
		t.Fatalf("result = %+v, want source llm with Docker and Kubernetes", res)
	}
	var g gapResp
	decodeBody(t, do(t, srv, request{"GET", "/api/users/1/gap", ""}), &g)
	var got []string
	for _, it := range g.Missing {
		got = append(got, it.Name+":"+it.Reason)
	}
	// Kubernetes brings its parent DevOps at level 2.
	if want := []string{"Docker:goal", "Kubernetes:goal", "DevOps:ancestor"}; !reflect.DeepEqual(got, want) {
		t.Errorf("gap = %v, want %v", got, want)
	}
}
