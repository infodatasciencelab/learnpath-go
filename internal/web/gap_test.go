package web_test

import (
	"reflect"
	"strings"
	"testing"

	learnpath "github.com/infodatasciencelab/learnpath-go"
)

type gapItemResp struct {
	SkillID     int    `json:"skill_id"`
	Name        string `json:"name"`
	Current     int    `json:"current"`
	CurrentName string `json:"current_name"`
	Target      int    `json:"target"`
	TargetName  string `json:"target_name"`
	Reason      string `json:"reason"`
}

type manualResp struct {
	SkillID int    `json:"skill_id"`
	Name    string `json:"name"`
	Action  string `json:"action"`
	Level   int    `json:"level"`
}

type gapResp struct {
	UserID  int64         `json:"user_id"`
	Goal    *goalResp     `json:"goal"`
	Notice  string        `json:"notice"`
	Missing []gapItemResp `json:"missing"`
	Manual  []manualResp  `json:"manual"`
}

// Each case runs on a fresh server with user 1 and no goal; see TestAPI.
func TestGapAPI(t *testing.T) {
	d, err := learnpath.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	levelName := func(l int) string { return []string{"none", "aware", "basic", "working", "advanced", "expert"}[l] }
	item := func(id int, name string, cur, target int, reason string) gapItemResp {
		return gapItemResp{SkillID: id, Name: name, Current: cur, CurrentName: levelName(cur),
			Target: target, TargetName: levelName(target), Reason: reason}
	}
	// The backend-go role (Golang 4, REST API 3, PostgreSQL 3, Docker 3, Git 3,
	// Microservices 2) with ancestors SQL (of PostgreSQL) and API (of REST API).
	docker := item(13, "Docker", 0, 3, "goal")
	postgres := item(14, "PostgreSQL", 0, 3, "goal")
	golang := item(52, "Golang", 0, 4, "goal")
	micro := item(71, "Microservices", 0, 2, "goal")
	sql := item(92, "SQL", 0, 2, "ancestor")
	api := item(221, "API", 0, 2, "ancestor")
	git := item(233, "Git", 0, 3, "goal")
	rest := item(377, "REST API", 0, 3, "goal")

	setRole := request{"PUT", "/api/users/1/goal", `{"kind": "role", "role_id": "backend-go"}`}
	setStack := request{"PUT", "/api/users/1/goal", `{"kind": "stack", "skill_id": 52}`}
	setProject := request{"PUT", "/api/users/1/goal", `{"kind": "project", "project": "a chat server"}`}
	addREST := request{"PUT", "/api/users/1/gap/manual/377", `{"action": "add", "level": 2}`}
	removeMicro := request{"PUT", "/api/users/1/gap/manual/71", `{"action": "remove"}`}
	getGap := request{"GET", "/api/users/1/gap", ""}

	roleGoal := &goalResp{Kind: "role", RoleID: "backend-go", RoleName: "Backend Go Developer"}
	stackGoal := &goalResp{Kind: "stack", SkillID: 52, SkillName: "Golang"}
	restManual := manualResp{SkillID: 377, Name: "REST API", Action: "add", Level: 2}

	tests := []struct {
		name       string
		setup      []request
		call       request
		wantStatus int
		wantErr    string
		wantGap    *gapResp
	}{
		{name: "no goal yet", call: getGap, wantStatus: 200,
			wantGap: &gapResp{UserID: 1, Notice: "user has no goal yet", Missing: []gapItemResp{}, Manual: []manualResp{}}},
		{name: "role goal, empty profile: role skills plus ancestors at 2", setup: []request{setRole}, call: getGap,
			wantStatus: 200, wantGap: &gapResp{UserID: 1, Goal: roleGoal,
				Missing: []gapItemResp{docker, postgres, golang, micro, sql, api, git, rest}, Manual: []manualResp{}}},
		{name: "role goal, skills the user has are left out or shown from their level",
			setup: []request{setRole,
				{"PUT", "/api/users/1/skills/52", `{"level": 1}`},
				{"PUT", "/api/users/1/skills/13", `{"level": 3}`},
				{"PUT", "/api/users/1/skills/233", `{"level": 4}`},
				{"PUT", "/api/users/1/skills/92", `{"level": 2}`}},
			call: getGap, wantStatus: 200, wantGap: &gapResp{UserID: 1, Goal: roleGoal,
				Missing: []gapItemResp{postgres, item(52, "Golang", 1, 4, "goal"), micro, api, rest}, Manual: []manualResp{}}},
		{name: "stack goal: that one skill at working level", setup: []request{setStack}, call: getGap,
			wantStatus: 200, wantGap: &gapResp{UserID: 1, Goal: stackGoal,
				Missing: []gapItemResp{item(52, "Golang", 0, 3, "goal")}, Manual: []manualResp{}}},
		{name: "project goal: skills not picked yet", setup: []request{setProject}, call: getGap,
			wantStatus: 200, wantGap: &gapResp{UserID: 1, Goal: &goalResp{Kind: "project", Project: "a chat server"},
				Notice: "the skills for a project goal are not picked yet", Missing: []gapItemResp{}, Manual: []manualResp{}}},

		{name: "manual addition is marked manual and brings its ancestor", setup: []request{setStack}, call: addREST,
			wantStatus: 200, wantGap: &gapResp{UserID: 1, Goal: stackGoal,
				Missing: []gapItemResp{item(52, "Golang", 0, 3, "goal"), api, item(377, "REST API", 0, 2, "manual")},
				Manual:  []manualResp{restManual}}},
		{name: "manual removal drops a goal skill and is listed", setup: []request{setRole}, call: removeMicro,
			wantStatus: 200, wantGap: &gapResp{UserID: 1, Goal: roleGoal,
				Missing: []gapItemResp{docker, postgres, golang, sql, api, git, rest},
				Manual:  []manualResp{{SkillID: 71, Name: "Microservices", Action: "remove"}}}},
		{name: "removing REST API drops API, which only it needed", setup: []request{setRole},
			call:       request{"PUT", "/api/users/1/gap/manual/377", `{"action": "remove"}`},
			wantStatus: 200, wantGap: &gapResp{UserID: 1, Goal: roleGoal,
				Missing: []gapItemResp{docker, postgres, golang, micro, sql, git},
				Manual:  []manualResp{{SkillID: 377, Name: "REST API", Action: "remove"}}}},
		{name: "manual changes survive a goal change", setup: []request{setRole, addREST, removeMicro, setStack},
			call: getGap, wantStatus: 200, wantGap: &gapResp{UserID: 1, Goal: stackGoal,
				Missing: []gapItemResp{item(52, "Golang", 0, 3, "goal"), api, item(377, "REST API", 0, 2, "manual")},
				Manual:  []manualResp{{SkillID: 71, Name: "Microservices", Action: "remove"}, restManual}}},
		{name: "manual changes work before a goal is set", call: addREST, wantStatus: 200,
			wantGap: &gapResp{UserID: 1, Notice: "user has no goal yet",
				Missing: []gapItemResp{api, item(377, "REST API", 0, 2, "manual")}, Manual: []manualResp{restManual}}},
		{name: "undo a manual addition", setup: []request{setStack, addREST},
			call: request{"DELETE", "/api/users/1/gap/manual/377", ""}, wantStatus: 200,
			wantGap: &gapResp{UserID: 1, Goal: stackGoal,
				Missing: []gapItemResp{item(52, "Golang", 0, 3, "goal")}, Manual: []manualResp{}}},
		{name: "undo a manual removal brings the goal skill back", setup: []request{setRole, removeMicro},
			call: request{"DELETE", "/api/users/1/gap/manual/71", ""}, wantStatus: 200,
			wantGap: &gapResp{UserID: 1, Goal: roleGoal,
				Missing: []gapItemResp{docker, postgres, golang, micro, sql, api, git, rest}, Manual: []manualResp{}}},

		{name: "unknown action", call: request{"PUT", "/api/users/1/gap/manual/13", `{"action": "keep"}`},
			wantStatus: 400, wantErr: `action "keep" is not add or remove`},
		{name: "addition without level", call: request{"PUT", "/api/users/1/gap/manual/13", `{"action": "add"}`},
			wantStatus: 400, wantErr: "level 0 is not between 1 and 5"},
		{name: "removal with level", call: request{"PUT", "/api/users/1/gap/manual/13", `{"action": "remove", "level": 2}`},
			wantStatus: 400, wantErr: "a removal has no level"},
		{name: "manual change for unknown skill", call: request{"PUT", "/api/users/1/gap/manual/999999", `{"action": "remove"}`},
			wantStatus: 404, wantErr: "skill 999999 does not exist"},
		{name: "gap with bad user id", call: request{"GET", "/api/users/x/gap", ""},
			wantStatus: 400, wantErr: `user id "x" is not a number`},
		{name: "gap for missing user", call: request{"GET", "/api/users/99/gap", ""},
			wantStatus: 404, wantErr: "user 99: not found"},
		{name: "manual change for missing user", call: request{"PUT", "/api/users/99/gap/manual/13", `{"action": "remove"}`},
			wantStatus: 404, wantErr: "user 99: not found"},
		{name: "undo for missing user", call: request{"DELETE", "/api/users/99/gap/manual/13", ""},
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
			switch {
			case tt.wantErr != "":
				var got errorResp
				decodeBody(t, resp, &got)
				if !strings.Contains(got.Error, tt.wantErr) {
					t.Errorf("error = %q, want it to contain %q", got.Error, tt.wantErr)
				}
			case tt.wantGap != nil:
				var got gapResp
				decodeBody(t, resp, &got)
				if !reflect.DeepEqual(&got, tt.wantGap) {
					t.Errorf("gap = %+v\nwant  %+v", got, *tt.wantGap)
				}
			}
		})
	}
}
