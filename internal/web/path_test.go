package web_test

import (
	"reflect"
	"strings"
	"testing"

	learnpath "github.com/infodatasciencelab/learnpath-go"
)

type stepResp struct {
	SkillID    int    `json:"skill_id"`
	Name       string `json:"name"`
	From       int    `json:"from"`
	FromName   string `json:"from_name"`
	Target     int    `json:"target"`
	TargetName string `json:"target_name"`
	Reason     string `json:"reason"`
	Status     string `json:"status"`
}

type skillRefResp struct {
	SkillID int    `json:"skill_id"`
	Name    string `json:"name"`
}

type changesResp struct {
	Added            []skillRefResp `json:"added"`
	Obsoleted        []skillRefResp `json:"obsoleted"`
	Kept             []skillRefResp `json:"kept"`
	KeptDone         []skillRefResp `json:"kept_done"`
	DoneStillMissing []skillRefResp `json:"done_still_missing"`
}

type pathResp struct {
	UserID  int64        `json:"user_id"`
	Goal    *goalResp    `json:"goal"`
	Notice  string       `json:"notice"`
	Steps   []stepResp   `json:"steps"`
	Next    *stepResp    `json:"next"`
	Todo    int          `json:"todo"`
	Done    int          `json:"done"`
	Changes *changesResp `json:"changes"`
}

// pathSummary is the part of a path response the table compares: step ids
// with status in path order, the next step, the counts and the changes as
// skill ids.
type pathSummary struct {
	Steps                                              []string
	Next                                               int
	Todo, Done                                         int
	Added, Obsoleted, Kept, KeptDone, DoneStillMissing []int
	Notice                                             string
}

func summarize(p pathResp) pathSummary {
	ids := func(refs []skillRefResp) []int {
		out := []int{}
		for _, r := range refs {
			out = append(out, r.SkillID)
		}
		return out
	}
	s := pathSummary{Steps: []string{}, Todo: p.Todo, Done: p.Done, Notice: p.Notice}
	for _, st := range p.Steps {
		s.Steps = append(s.Steps, st.Name+":"+st.Status)
	}
	if p.Next != nil {
		s.Next = p.Next.SkillID
	}
	if c := p.Changes; c != nil {
		s.Added, s.Obsoleted, s.Kept = ids(c.Added), ids(c.Obsoleted), ids(c.Kept)
		s.KeptDone, s.DoneStillMissing = ids(c.KeptDone), ids(c.DoneStillMissing)
	}
	return s
}

// Each case runs on a fresh server with user 1 and no goal; see TestAPI.
func TestPathAPI(t *testing.T) {
	d, err := learnpath.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	setRole := request{"PUT", "/api/users/1/goal", `{"kind": "role", "role_id": "backend-go"}`}
	setStackDocker := request{"PUT", "/api/users/1/goal", `{"kind": "stack", "skill_id": 13}`}
	setStackGo := request{"PUT", "/api/users/1/goal", `{"kind": "stack", "skill_id": 52}`}
	build := request{"POST", "/api/users/1/path", ""}
	doneGo := request{"POST", "/api/users/1/path/steps/52/done", ""}
	getPath := request{"GET", "/api/users/1/path", ""}
	none := []int{}

	// backend-go from an empty profile, in path order: Golang (gap 4) first;
	// Docker and Git (3); Microservices and SQL (2); then PostgreSQL (3), ready
	// once SQL is placed, before API (2); REST API last, after API.
	roleOrder := []string{"Golang", "Docker", "Git", "Microservices", "SQL", "PostgreSQL", "API", "REST API"}
	withStatus := func(names []string, status map[string]string, def string) []string {
		out := []string{}
		for _, n := range names {
			s := def
			if v, ok := status[n]; ok {
				s = v
			}
			out = append(out, n+":"+s)
		}
		return out
	}

	tests := []struct {
		name       string
		setup      []request
		call       request
		wantStatus int
		wantErr    string
		want       *pathSummary
	}{
		{name: "no path yet", call: getPath, wantStatus: 200,
			want: &pathSummary{Steps: []string{}}},
		{name: "build a path for a role", setup: []request{setRole}, call: build, wantStatus: 200,
			want: &pathSummary{Steps: withStatus(roleOrder, nil, "todo"), Next: 52, Todo: 8,
				Added: []int{13, 14, 52, 71, 92, 221, 233, 377}, Obsoleted: none, Kept: none, KeptDone: none, DoneStillMissing: none}},
		{name: "GET shows the saved path without changes", setup: []request{setRole, build}, call: getPath, wantStatus: 200,
			want: &pathSummary{Steps: withStatus(roleOrder, nil, "todo"), Next: 52, Todo: 8}},
		{name: "rebuilding with nothing changed keeps every step", setup: []request{setRole, build}, call: build, wantStatus: 200,
			want: &pathSummary{Steps: withStatus(roleOrder, nil, "todo"), Next: 52, Todo: 8,
				Added: none, Obsoleted: none, Kept: []int{13, 14, 52, 71, 92, 221, 233, 377}, KeptDone: none, DoneStillMissing: none}},
		{name: "completing a step moves next along", setup: []request{setRole, build}, call: doneGo, wantStatus: 200,
			want: &pathSummary{Steps: withStatus(roleOrder, map[string]string{"Golang": "done"}, "todo"), Next: 13, Todo: 7, Done: 1}},
		{name: "goal change: done stays done, unneeded todo steps become obsolete",
			setup: []request{setRole, build, doneGo, setStackDocker}, call: build, wantStatus: 200,
			want: &pathSummary{Steps: withStatus(roleOrder, map[string]string{"Golang": "done", "Docker": "todo"}, "obsolete"),
				Next: 13, Todo: 1, Done: 1,
				Added: none, Obsoleted: []int{14, 71, 92, 221, 233, 377}, Kept: []int{13}, KeptDone: []int{52}, DoneStillMissing: none}},
		{name: "a done skill needed at a higher level is reported, the step stays done",
			setup: []request{setStackGo, build, doneGo, setRole}, call: build, wantStatus: 200,
			want: &pathSummary{
				// The done Golang step went 0 -> 3: a gap of 3, tied with
				// Docker and Git, so it sits between them by skill id.
				Steps: []string{"Docker:todo", "Golang:done", "Git:todo", "Microservices:todo", "SQL:todo", "PostgreSQL:todo", "API:todo", "REST API:todo"},
				Next:  13, Todo: 7, Done: 1,
				Added: []int{13, 14, 71, 92, 221, 233, 377}, Obsoleted: none, Kept: none, KeptDone: []int{52}, DoneStillMissing: []int{52}}},
		{name: "building without a goal gives an empty path and a notice", call: build, wantStatus: 200,
			want: &pathSummary{Steps: []string{}, Notice: "user has no goal yet",
				Added: none, Obsoleted: none, Kept: none, KeptDone: none, DoneStillMissing: none}},

		{name: "completing a step that is not in the path", call: doneGo, wantStatus: 404, wantErr: "step for skill 52: not found"},
		{name: "completing an obsolete step", setup: []request{setRole, build, setStackDocker, build}, call: doneGo,
			wantStatus: 409, wantErr: "skill 52: step is obsolete"},
		{name: "completing a step with a bad skill id", call: request{"POST", "/api/users/1/path/steps/x/done", ""},
			wantStatus: 400, wantErr: `skill id "x" is not a number`},
		{name: "path of a missing user", call: request{"GET", "/api/users/99/path", ""}, wantStatus: 404, wantErr: "user 99: not found"},
		{name: "building the path of a missing user", call: request{"POST", "/api/users/99/path", ""}, wantStatus: 404, wantErr: "user 99: not found"},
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
			switch {
			case tt.wantErr != "":
				var got errorResp
				decodeBody(t, resp, &got)
				if !strings.Contains(got.Error, tt.wantErr) {
					t.Errorf("error = %q, want it to contain %q", got.Error, tt.wantErr)
				}
			case tt.want != nil:
				var got pathResp
				decodeBody(t, resp, &got)
				if s := summarize(got); !reflect.DeepEqual(s, *tt.want) {
					t.Errorf("path = %+v\nwant   %+v", s, *tt.want)
				}
			}
		})
	}
}

func TestCompletingAStepRaisesTheProfileLevel(t *testing.T) {
	d, err := learnpath.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	srv := newServer(t, d)
	for _, r := range []request{
		{"PUT", "/api/users/1/skills/52", `{"level": 1, "years": 2}`},
		{"PUT", "/api/users/1/goal", `{"kind": "stack", "skill_id": 52}`},
		{"POST", "/api/users/1/path", ""},
		{"POST", "/api/users/1/path/steps/52/done", ""},
	} {
		if resp := do(t, srv, r); resp.StatusCode != 200 {
			t.Fatalf("%s %s: status %d", r.method, r.path, resp.StatusCode)
		}
	}
	var p profileResp
	decodeBody(t, do(t, srv, request{"GET", "/api/users/1", ""}), &p)
	want := []skillResp{{SkillID: 52, Name: "Golang", Level: 3, LevelName: "working", Years: 2}}
	if !reflect.DeepEqual(p.Skills, want) {
		t.Errorf("skills = %+v, want %+v", p.Skills, want)
	}

	var g gapResp
	decodeBody(t, do(t, srv, request{"GET", "/api/users/1/gap", ""}), &g)
	if len(g.Missing) != 0 {
		t.Errorf("gap after completing the only step = %+v, want empty", g.Missing)
	}
}
