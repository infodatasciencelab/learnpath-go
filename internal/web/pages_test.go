package web_test

import (
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	learnpath "github.com/infodatasciencelab/learnpath-go"
)

// formPost is a page form submission.
type formPost struct {
	path   string
	fields url.Values
}

// noRedirect returns a client that reports redirects instead of following them.
func noRedirect(c *http.Client) *http.Client {
	cc := *c
	cc.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &cc
}

func readAll(t *testing.T, resp *http.Response) string {
	t.Helper()
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	return string(b)
}

// Each case runs on a fresh server with user 1 ("Ada") and no goal. setup uses
// the JSON API; the call is a GET (empty fields) or a form POST. For a
// redirect, the test checks Location, then GETs it and checks that page.
func TestPages(t *testing.T) {
	d, err := learnpath.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	setRole := request{"PUT", "/api/users/1/goal", `{"kind": "role", "role_id": "backend-go"}`}
	addGo := request{"PUT", "/api/users/1/skills/52", `{"level": 1, "years": 2}`}
	build := request{"POST", "/api/users/1/path", ""}
	removeMicro := request{"PUT", "/api/users/1/gap/manual/71", `{"action": "remove"}`}
	get := func(path string) formPost { return formPost{path: path} }
	post := func(path string, kv ...string) formPost {
		v := url.Values{}
		for i := 0; i+1 < len(kv); i += 2 {
			v.Add(kv[i], kv[i+1])
		}
		if len(v) == 0 { // a POST without fields still sends a form body
			v = url.Values{"_": {""}}
		}
		return formPost{path: path, fields: v}
	}

	tests := []struct {
		name         string
		setup        []request
		call         formPost
		wantStatus   int
		wantLocation string
		wantContains []string // in the page, or in the page redirected to
		wantMissing  []string
	}{
		{name: "home lists users and the create form", call: get("/"), wantStatus: 200,
			wantContains: []string{`<a href="/users/1">Ada</a>`, `action="/users"`}},
		{name: "create a user", call: post("/users", "name", "  Bob "), wantStatus: 303, wantLocation: "/users/2",
			wantContains: []string{"<h1>Bob</h1>", "No skills yet."}},
		{name: "user input is escaped", call: post("/users", "name", "<script>x</script>"), wantStatus: 303,
			wantLocation: "/users/2", wantContains: []string{"&lt;script&gt;x&lt;/script&gt;"}, wantMissing: []string{"<script>x"}},
		{name: "create a user without a name", call: post("/users", "name", " "), wantStatus: 400,
			wantContains: []string{"name is empty"}},

		{name: "profile shows skills and the goal", setup: []request{addGo, setRole}, call: get("/users/1"), wantStatus: 200,
			wantContains: []string{"<td>Golang</td>", "1 · aware", "<td>2</td>", "Role: <strong>Backend Go Developer</strong>"}},
		{name: "profile of a missing user", call: get("/users/99"), wantStatus: 404, wantContains: []string{"user 99: not found"}},
		{name: "profile with a bad id", call: get("/users/abc"), wantStatus: 400, wantContains: []string{`id &#34;abc&#34; is not a number`}},
		{name: "save a skill", call: post("/users/1/skills", "skill_id", "75", "level", "4", "years", "8"), wantStatus: 303,
			wantLocation: "/users/1", wantContains: []string{"<td>Python</td>", "4 · advanced", "<td>8</td>"}},
		{name: "save a skill with empty years", call: post("/users/1/skills", "skill_id", "75", "level", "3", "years", ""), wantStatus: 303,
			wantLocation: "/users/1", wantContains: []string{"<td>Python</td>", "3 · working"}},
		{name: "save a skill with a bad level", call: post("/users/1/skills", "skill_id", "75", "level", "9"), wantStatus: 400,
			wantContains: []string{"level 9 is not between 1 and 5"}},
		{name: "save a skill with a non-numeric level", call: post("/users/1/skills", "skill_id", "75", "level", "high"), wantStatus: 400,
			wantContains: []string{"level &#34;high&#34; is not a number"}},
		{name: "save an unknown skill", call: post("/users/1/skills", "skill_id", "999999", "level", "3"), wantStatus: 400,
			wantContains: []string{"skill 999999 does not exist"}},
		{name: "remove a skill", setup: []request{addGo}, call: post("/users/1/skills/52/delete"), wantStatus: 303,
			wantLocation: "/users/1", wantContains: []string{"No skills yet."}},
		{name: "set a role goal", call: post("/users/1/goal", "kind", "role", "role_id", "backend-go"), wantStatus: 303,
			wantLocation: "/users/1", wantContains: []string{"Role: <strong>Backend Go Developer</strong>"}},
		{name: "set a stack goal", call: post("/users/1/goal", "kind", "stack", "skill_id", "52"), wantStatus: 303,
			wantLocation: "/users/1", wantContains: []string{"New stack: <strong>Golang</strong>"}},
		{name: "set a project goal", call: post("/users/1/goal", "kind", "project", "project", "a chat server"), wantStatus: 303,
			wantLocation: "/users/1", wantContains: []string{"Project: <strong>a chat server</strong>"}},
		{name: "set an unknown role", call: post("/users/1/goal", "kind", "role", "role_id", "pilot"), wantStatus: 400,
			wantContains: []string{"role &#34;pilot&#34; does not exist"}},

		{name: "gap without a goal shows the notice", call: get("/users/1/gap"), wantStatus: 200,
			wantContains: []string{"user has no goal yet", "Nothing missing."}},
		{name: "gap for a role", setup: []request{addGo, setRole}, call: get("/users/1/gap"), wantStatus: 200,
			wantContains: []string{"<td>Golang</td>", "<td>aware</td>", "4 · advanced", "<td>API</td>", "<td>ancestor</td>"}},
		{name: "remove a skill from the gap", setup: []request{setRole},
			call: post("/users/1/gap/manual", "skill_id", "71", "action", "remove"), wantStatus: 303, wantLocation: "/users/1/gap",
			wantContains: []string{"<td>Microservices</td>\n    <td>removed</td>"}},
		{name: "add a skill to the gap", setup: []request{setRole},
			call: post("/users/1/gap/manual", "skill_id", "1319", "action", "add", "level", "2"), wantStatus: 303,
			wantLocation: "/users/1/gap", wantContains: []string{"<td>RAG</td>", "<td>manual</td>", "added at 2 · basic"}},
		{name: "undo a manual change", setup: []request{setRole, removeMicro},
			call: post("/users/1/gap/manual/71/undo"), wantStatus: 303, wantLocation: "/users/1/gap",
			wantContains: []string{"<td>Microservices</td>", "Manual changes stay when the goal changes"}},
		{name: "manual change with a bad action", call: post("/users/1/gap/manual", "skill_id", "71", "action", "keep"),
			wantStatus: 400, wantContains: []string{"action &#34;keep&#34; is not add or remove"}},

		{name: "path before it is built", call: get("/users/1/path"), wantStatus: 200,
			wantContains: []string{"No path yet."}},
		{name: "build the path shows the changes", setup: []request{addGo, setRole}, call: post("/users/1/path"), wantStatus: 200,
			wantContains: []string{"Path updated.", "Added: Docker, PostgreSQL, Golang", "Next: <strong>Docker</strong>", "0 done, 8 to do"}},
		{name: "path page shows steps in order with the next one", setup: []request{setRole, build}, call: get("/users/1/path"),
			wantStatus: 200, wantContains: []string{"Next: <strong>Golang</strong>", "<td>1</td>\n    <td>Golang</td>", "Mark done"},
			wantMissing: []string{"Path updated."}},
		{name: "mark a step done", setup: []request{setRole, build}, call: post("/users/1/path/steps/52/done"), wantStatus: 303,
			wantLocation: "/users/1/path", wantContains: []string{"1 done, 7 to do", "Next: <strong>Docker</strong>", `class="status-done"`}},
		{name: "mark an obsolete step done", setup: []request{setRole, build,
			{"PUT", "/api/users/1/goal", `{"kind": "stack", "skill_id": 13}`}, build},
			call: post("/users/1/path/steps/52/done"), wantStatus: 409, wantContains: []string{"step is obsolete"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := newServer(t, d)
			for _, r := range tt.setup {
				if resp := do(t, srv, r); resp.StatusCode >= 300 {
					t.Fatalf("setup %s %s: status %d", r.method, r.path, resp.StatusCode)
				}
			}
			client := noRedirect(srv.Client())
			var resp *http.Response
			var err error
			if tt.call.fields == nil {
				resp, err = client.Get(srv.URL + tt.call.path)
			} else {
				resp, err = client.PostForm(srv.URL+tt.call.path, tt.call.fields)
			}
			if err != nil {
				t.Fatalf("request: %v", err)
			}
			if resp.StatusCode != tt.wantStatus {
				t.Fatalf("status %d, want %d; body:\n%s", resp.StatusCode, tt.wantStatus, readAll(t, resp))
			}
			if tt.wantLocation != "" {
				if got := resp.Header.Get("Location"); got != tt.wantLocation {
					t.Fatalf("Location = %q, want %q", got, tt.wantLocation)
				}
				resp.Body.Close()
				if resp, err = client.Get(srv.URL + tt.wantLocation); err != nil {
					t.Fatalf("follow redirect: %v", err)
				}
			}
			if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
				t.Errorf("Content-Type = %q, want text/html", ct)
			}
			body := readAll(t, resp)
			for _, want := range tt.wantContains {
				if !strings.Contains(body, want) {
					t.Errorf("page does not contain %q; page:\n%s", want, body)
				}
			}
			for _, bad := range tt.wantMissing {
				if strings.Contains(body, bad) {
					t.Errorf("page contains %q", bad)
				}
			}
		})
	}
}
