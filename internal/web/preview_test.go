package web_test

import (
	"net/url"
	"reflect"
	"strings"
	"testing"

	learnpath "github.com/infodatasciencelab/learnpath-go"
)

type previewResp struct {
	UserID  int64        `json:"user_id"`
	Goal    *goalResp    `json:"goal"`
	Notice  string       `json:"notice"`
	Changes *changesResp `json:"changes"`
	Saved   bool         `json:"saved"`
}

// changeIDs is the part of a preview the table compares, as skill ids.
type changeIDs struct {
	Added, Obsoleted, Kept, KeptDone, DoneStillMissing []int
}

func idsOf(c *changesResp) changeIDs {
	ids := func(refs []skillRefResp) []int {
		out := []int{}
		for _, r := range refs {
			out = append(out, r.SkillID)
		}
		return out
	}
	if c == nil {
		return changeIDs{}
	}
	return changeIDs{ids(c.Added), ids(c.Obsoleted), ids(c.Kept), ids(c.KeptDone), ids(c.DoneStillMissing)}
}

// Each case runs on a fresh server with user 1. Every successful preview is
// checked to have saved nothing: the profile and the path read the same
// before and after.
func TestPreviewAPI(t *testing.T) {
	d, err := learnpath.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	role := request{"PUT", "/api/users/1/goal", `{"kind": "role", "role_id": "backend-go"}`}
	build := request{"POST", "/api/users/1/path", ""}
	doneGo := request{"POST", "/api/users/1/path/steps/52/done", ""}
	addRedis := request{"PUT", "/api/users/1/gap/manual/19", `{"action": "add", "level": 3}`}
	preview := func(body string) request { return request{"POST", "/api/users/1/goal/preview", body} }
	roleSteps := []int{13, 14, 52, 71, 92, 221, 233, 377}
	none := []int{}

	tests := []struct {
		name       string
		setup      []request
		call       request
		wantStatus int
		wantErr    string
		want       changeIDs
		wantGoal   string // role or skill name of the previewed goal
		wantNotice string
	}{
		{name: "a role goal before any path adds every step", call: preview(`{"kind": "role", "role_id": "backend-go"}`),
			wantStatus: 200, want: changeIDs{roleSteps, none, none, none, none}, wantGoal: "Backend Go Developer"},
		{name: "a stack goal after a role path keeps one step and obsoletes the rest",
			setup: []request{role, build}, call: preview(`{"kind": "stack", "skill_id": 13}`), wantStatus: 200,
			want: changeIDs{none, []int{14, 52, 71, 92, 221, 233, 377}, []int{13}, none, none}, wantGoal: "Docker"},
		{name: "done steps stay done", setup: []request{role, build, doneGo}, call: preview(`{"kind": "stack", "skill_id": 13}`),
			wantStatus: 200, want: changeIDs{none, []int{14, 71, 92, 221, 233, 377}, []int{13}, []int{52}, none}, wantGoal: "Docker"},
		{name: "manual additions survive the change", setup: []request{role, build, addRedis}, call: preview(`{"kind": "stack", "skill_id": 13}`),
			wantStatus: 200, want: changeIDs{[]int{19}, []int{14, 52, 71, 92, 221, 233, 377}, []int{13}, none, none}, wantGoal: "Docker"},
		{name: "a project goal never calls the model and says so", setup: []request{role, build},
			call: preview(`{"kind": "project", "project": "A chat server in Go"}`), wantStatus: 200,
			want: changeIDs{none, roleSteps, none, none, none}, wantNotice: "never calls the model"},
		{name: "an unknown role", call: preview(`{"kind": "role", "role_id": "astronaut"}`), wantStatus: 400, wantErr: "astronaut"},
		{name: "a bad body", call: preview(`{"kind": "role", "extra": 1}`), wantStatus: 400, wantErr: "invalid JSON body"},
		{name: "a missing user", call: request{"POST", "/api/users/99/goal/preview", `{"kind": "stack", "skill_id": 13}`},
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
			before := readAll(t, do(t, srv, request{"GET", "/api/users/1", ""})) + readAll(t, do(t, srv, request{"GET", "/api/users/1/path", ""}))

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
			var got previewResp
			decodeBody(t, resp, &got)
			if c := idsOf(got.Changes); !reflect.DeepEqual(c, tt.want) {
				t.Errorf("changes = %+v\nwant      %+v", c, tt.want)
			}
			if got.Saved || got.Goal == nil || (tt.wantGoal != "" && got.Goal.RoleName+got.Goal.SkillName != tt.wantGoal) {
				t.Errorf("preview = %+v, want goal %q and saved false", got, tt.wantGoal)
			}
			if !strings.Contains(got.Notice, tt.wantNotice) || (tt.wantNotice == "" && got.Notice != "") {
				t.Errorf("notice = %q, want it to contain %q", got.Notice, tt.wantNotice)
			}
			after := readAll(t, do(t, srv, request{"GET", "/api/users/1", ""})) + readAll(t, do(t, srv, request{"GET", "/api/users/1/path", ""}))
			if after != before {
				t.Errorf("the preview changed saved data:\nbefore %s\nafter  %s", before, after)
			}
		})
	}
}

func TestPreviewPage(t *testing.T) {
	d, err := learnpath.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	srv := newServer(t, d)
	for _, r := range []request{
		{"PUT", "/api/users/1/goal", `{"kind": "role", "role_id": "backend-go"}`},
		{"POST", "/api/users/1/path", ""},
	} {
		if resp := do(t, srv, r); resp.StatusCode != 200 {
			t.Fatalf("setup %s %s: status %d", r.method, r.path, resp.StatusCode)
		}
	}
	page := readAll(t, do(t, srv, request{"GET", "/users/1/path", ""}))
	if !strings.Contains(page, `action="/users/1/path/preview"`) || strings.Contains(page, "Preview, nothing saved") {
		t.Fatalf("path page: want the preview forms and no preview yet")
	}
	resp, err := srv.Client().PostForm(srv.URL+"/users/1/path/preview", url.Values{"kind": {"stack"}, "skill_id": {"13"}})
	if err != nil {
		t.Fatalf("POST preview form: %v", err)
	}
	if resp.StatusCode != 200 {
		t.Fatalf("POST preview form: status %d", resp.StatusCode)
	}
	page = readAll(t, resp)
	for _, s := range []string{"Preview, nothing saved", "Docker (new stack)", "It would make obsolete", "It would keep Docker"} {
		if !strings.Contains(page, s) {
			t.Errorf("preview page lacks %q", s)
		}
	}
	// The saved path is unchanged: every step is still todo.
	if page = readAll(t, do(t, srv, request{"GET", "/users/1/path", ""})); strings.Contains(page, `class="status-obsolete"`) {
		t.Error("the preview made steps obsolete in the saved path")
	}
}
