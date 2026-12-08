package web_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	learnpath "github.com/infodatasciencelab/learnpath-go"
	"github.com/infodatasciencelab/learnpath-go/internal/agent"
	"github.com/infodatasciencelab/learnpath-go/internal/coach"
	"github.com/infodatasciencelab/learnpath-go/internal/store"
	"github.com/infodatasciencelab/learnpath-go/internal/web"
)

// Response shapes, decoded so tests compare values, not raw JSON text.
type skillResp struct {
	SkillID   int    `json:"skill_id"`
	Name      string `json:"name"`
	Level     int    `json:"level"`
	LevelName string `json:"level_name"`
	Years     int    `json:"years"`
}

type goalResp struct {
	Kind      string `json:"kind"`
	RoleID    string `json:"role_id"`
	RoleName  string `json:"role_name"`
	Project   string `json:"project"`
	SkillID   int    `json:"skill_id"`
	SkillName string `json:"skill_name"`
}

type profileResp struct {
	ID     int64       `json:"id"`
	Name   string      `json:"name"`
	Skills []skillResp `json:"skills"`
	Goal   *goalResp   `json:"goal"`
}

type errorResp struct {
	Error string `json:"error"`
}

type request struct {
	method, path, body string
}

// newServer returns a test server backed by the real data and its own
// in-memory store, with one user (id 1, "Ada") already created. The agent
// runs with the model off: every pick is the keyword fallback.
func newServer(t *testing.T, d learnpath.Data) *httptest.Server {
	t.Helper()
	return newServerWith(t, d, agent.New(nil, d.Graph))
}

// newServerWith is newServer with a chosen skill picker; the coach's model is
// off.
func newServerWith(t *testing.T, d learnpath.Data, picker web.SkillPicker) *httptest.Server {
	t.Helper()
	return newServerFull(t, d, picker, coach.New(nil))
}

// newServerFull is newServer with a chosen skill picker and coach. The badge
// says the AI is off.
func newServerFull(t *testing.T, d learnpath.Data, picker web.SkillPicker, coacher web.Coacher) *httptest.Server {
	t.Helper()
	return newServerMode(t, d, picker, coacher, web.AIOff)
}

// newServerMode is newServerFull with a chosen mode for the badge.
func newServerMode(t *testing.T, d learnpath.Data, picker web.SkillPicker, coacher web.Coacher, mode web.AIMode) *httptest.Server {
	t.Helper()
	st, err := store.Open(context.Background(), ":memory:")
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	t.Cleanup(func() { st.Close() })
	if _, err := st.CreateUser(context.Background(), "Ada"); err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	ws, err := web.New(st, d.Graph, d.Roles, picker, coacher, mode, logger)
	if err != nil {
		t.Fatalf("web.New: %v", err)
	}
	srv := httptest.NewServer(ws.Handler())
	t.Cleanup(srv.Close)
	return srv
}

func do(t *testing.T, srv *httptest.Server, r request) *http.Response {
	t.Helper()
	req, err := http.NewRequest(r.method, srv.URL+r.path, strings.NewReader(r.body))
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", r.method, r.path, err)
	}
	t.Cleanup(func() { resp.Body.Close() })
	return resp
}

func decodeBody(t *testing.T, resp *http.Response, v any) {
	t.Helper()
	if err := json.NewDecoder(resp.Body).Decode(v); err != nil {
		t.Fatalf("decode response: %v", err)
	}
}

// ada builds the expected profile of the pre-created user.
func ada(goal *goalResp, sks ...skillResp) *profileResp {
	if sks == nil {
		sks = []skillResp{}
	}
	return &profileResp{ID: 1, Name: "Ada", Skills: sks, Goal: goal}
}

// Each case runs on a fresh server: setup requests must succeed, then call is
// checked. A case must pass when run on its own.
func TestAPI(t *testing.T) {
	d, err := learnpath.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	addPython := request{"PUT", "/api/users/1/skills/75", `{"level": 4, "years": 8}`}
	addGolang := request{"PUT", "/api/users/1/skills/52", `{"level": 1}`}
	setRole := request{"PUT", "/api/users/1/goal", `{"kind": "role", "role_id": "backend-go"}`}
	roleGoal := &goalResp{Kind: "role", RoleID: "backend-go", RoleName: "Backend Go Developer"}
	python4 := skillResp{SkillID: 75, Name: "Python", Level: 4, LevelName: "advanced", Years: 8}
	golang1 := skillResp{SkillID: 52, Name: "Golang", Level: 1, LevelName: "aware"}

	tests := []struct {
		name        string
		setup       []request
		call        request
		wantStatus  int
		wantErr     string       // substring of the decoded "error" message
		wantProfile *profileResp // exact decoded profile
	}{
		{name: "create user", call: request{"POST", "/api/users", `{"name": " Bob "}`},
			wantStatus: 201, wantProfile: &profileResp{ID: 2, Name: "Bob", Skills: []skillResp{}}},
		{name: "create user without name", call: request{"POST", "/api/users", `{"name": ""}`},
			wantStatus: 400, wantErr: "name is empty"},
		{name: "create user with unknown field", call: request{"POST", "/api/users", `{"nam": "Bob"}`},
			wantStatus: 400, wantErr: `unknown field "nam"`},
		{name: "create user with bad JSON", call: request{"POST", "/api/users", `{`},
			wantStatus: 400, wantErr: "invalid JSON"},
		{name: "create user with two objects", call: request{"POST", "/api/users", `{"name":"a"}{"name":"b"}`},
			wantStatus: 400, wantErr: "more than one value"},

		{name: "get new user", call: request{"GET", "/api/users/1", ""},
			wantStatus: 200, wantProfile: ada(nil)},
		{name: "get user with skills and goal", setup: []request{addPython, addGolang, setRole},
			call: request{"GET", "/api/users/1", ""}, wantStatus: 200, wantProfile: ada(roleGoal, golang1, python4)},
		{name: "get missing user", call: request{"GET", "/api/users/99", ""},
			wantStatus: 404, wantErr: "user 99: not found"},
		{name: "get user with bad id", call: request{"GET", "/api/users/abc", ""},
			wantStatus: 400, wantErr: `user id "abc" is not a number`},

		{name: "put skill", call: addPython, wantStatus: 200, wantProfile: ada(nil, python4)},
		{name: "put skill without years", call: addGolang, wantStatus: 200, wantProfile: ada(nil, golang1)},
		{name: "put skill again updates it", setup: []request{addPython},
			call:       request{"PUT", "/api/users/1/skills/75", `{"level": 5, "years": 9}`},
			wantStatus: 200, wantProfile: ada(nil, skillResp{SkillID: 75, Name: "Python", Level: 5, LevelName: "expert", Years: 9})},
		{name: "put skill level 6", call: request{"PUT", "/api/users/1/skills/75", `{"level": 6}`},
			wantStatus: 400, wantErr: "level 6 is not between 1 and 5"},
		{name: "put skill negative years", call: request{"PUT", "/api/users/1/skills/75", `{"level": 3, "years": -1}`},
			wantStatus: 400, wantErr: "years -1"},
		{name: "put unknown skill", call: request{"PUT", "/api/users/1/skills/999999", `{"level": 3}`},
			wantStatus: 404, wantErr: "skill 999999 does not exist"},
		{name: "put skill with bad skill id", call: request{"PUT", "/api/users/1/skills/go", `{"level": 3}`},
			wantStatus: 400, wantErr: `skill id "go" is not a number`},
		{name: "put skill for missing user", call: request{"PUT", "/api/users/99/skills/75", `{"level": 3}`},
			wantStatus: 404, wantErr: "user 99: not found"},

		{name: "delete skill keeps the others", setup: []request{addPython, addGolang},
			call: request{"DELETE", "/api/users/1/skills/75", ""}, wantStatus: 200, wantProfile: ada(nil, golang1)},
		{name: "delete skill the user does not have", setup: []request{addGolang},
			call: request{"DELETE", "/api/users/1/skills/75", ""}, wantStatus: 200, wantProfile: ada(nil, golang1)},
		{name: "delete skill for missing user", call: request{"DELETE", "/api/users/99/skills/75", ""},
			wantStatus: 404, wantErr: "user 99: not found"},

		{name: "role goal", call: setRole, wantStatus: 200, wantProfile: ada(roleGoal)},
		{name: "project goal", call: request{"PUT", "/api/users/1/goal", `{"kind": "project", "project": " a chat server "}`},
			wantStatus: 200, wantProfile: ada(&goalResp{Kind: "project", Project: "a chat server"})},
		{name: "stack goal", call: request{"PUT", "/api/users/1/goal", `{"kind": "stack", "skill_id": 52}`},
			wantStatus: 200, wantProfile: ada(&goalResp{Kind: "stack", SkillID: 52, SkillName: "Golang"})},
		{name: "new goal replaces the old one", setup: []request{setRole},
			call:       request{"PUT", "/api/users/1/goal", `{"kind": "stack", "skill_id": 52}`},
			wantStatus: 200, wantProfile: ada(&goalResp{Kind: "stack", SkillID: 52, SkillName: "Golang"})},
		{name: "unknown role", call: request{"PUT", "/api/users/1/goal", `{"kind": "role", "role_id": "pilot"}`},
			wantStatus: 400, wantErr: `role "pilot" does not exist`},
		{name: "unknown goal kind", call: request{"PUT", "/api/users/1/goal", `{"kind": "career"}`},
			wantStatus: 400, wantErr: "not one of role, project, stack"},
		{name: "goal for missing user", call: request{"PUT", "/api/users/99/goal", `{"kind": "stack", "skill_id": 52}`},
			wantStatus: 404, wantErr: "user 99: not found"},

		// ServeMux answers these itself, in plain text.
		{name: "wrong method", call: request{"DELETE", "/api/users/1", ""}, wantStatus: 405},
		{name: "unknown path", call: request{"GET", "/api/nothing", ""}, wantStatus: 404},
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
			case tt.wantProfile != nil:
				var got profileResp
				decodeBody(t, resp, &got)
				if !reflect.DeepEqual(&got, tt.wantProfile) {
					t.Errorf("profile = %+v (goal %+v)\nwant      %+v (goal %+v)", got, got.Goal, *tt.wantProfile, tt.wantProfile.Goal)
				}
			}
		})
	}
}

func TestCreateUserLocation(t *testing.T) {
	d, err := learnpath.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	srv := newServer(t, d)
	resp := do(t, srv, request{"POST", "/api/users", `{"name":"Bob"}`})
	var p profileResp
	decodeBody(t, resp, &p)
	if got := resp.Header.Get("Location"); got != "/api/users/2" || p.ID != 2 {
		t.Errorf("Location = %q, id = %d; want /api/users/2 and 2", got, p.ID)
	}
}
