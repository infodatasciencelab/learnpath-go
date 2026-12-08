package web_test

import (
	"strings"
	"testing"

	learnpath "github.com/infodatasciencelab/learnpath-go"
)

// Each case runs on a fresh server with user 1 ("Ada"); the coach's model is
// off, so coaching is the fallback text.
func TestExportMarkdown(t *testing.T) {
	d, err := learnpath.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	role := request{"PUT", "/api/users/1/goal", `{"kind": "role", "role_id": "backend-go"}`}
	build := request{"POST", "/api/users/1/path", ""}
	coachGo := request{"POST", "/api/users/1/path/steps/52/coach", ""}
	doneGo := request{"POST", "/api/users/1/path/steps/52/done", ""}

	tests := []struct {
		name         string
		setup        []request
		path         string
		wantStatus   int
		wantContains []string
		wantMissing  []string
	}{
		{name: "no goal and no path", path: "/users/1/path.md", wantStatus: 200,
			wantContains: []string{"# Learning path: Ada\n", "Goal: none set.", "No path yet."},
			wantMissing:  []string{"| # |"}},
		{name: "a role path in path order", setup: []request{role, build}, path: "/users/1/path.md", wantStatus: 200,
			wantContains: []string{
				"Goal: the role Backend Go Developer.",
				"Progress: 0 done, 8 to do. Next: **Golang**, from none to 4 (advanced).",
				"| # | Skill | From | Target | Why | Status |",
				"| 1 | Golang | none | 4 · advanced | goal | todo |",
				"| 8 | REST API |",
				"_Exported by learnpath-go._"},
			wantMissing: []string{"## Coaching"}},
		{name: "coaching is exported under its step", setup: []request{role, build, coachGo}, path: "/users/1/path.md", wantStatus: 200,
			wantContains: []string{"## Coaching", "### Golang (to 4 · advanced; source: fallback)", "**Analogy:**", "**Pitfalls:**\n\n- ", "**First exercise:** Build the smallest thing that uses Golang"}},
		{name: "done steps show as done", setup: []request{role, build, doneGo}, path: "/users/1/path.md", wantStatus: 200,
			wantContains: []string{"Progress: 1 done, 7 to do.", "| Golang | none | 4 · advanced | goal | done |"}},
		{name: "a missing user", path: "/users/99/path.md", wantStatus: 404, wantContains: []string{"user 99: not found"}},
		// Errors are the HTML error page, as for the other pages.
		{name: "a bad user id", path: "/users/x/path.md", wantStatus: 400, wantContains: []string{`id &#34;x&#34; is not a number`}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := newServer(t, d)
			for _, r := range tt.setup {
				if resp := do(t, srv, r); resp.StatusCode >= 300 {
					t.Fatalf("setup %s %s: status %d", r.method, r.path, resp.StatusCode)
				}
			}
			resp := do(t, srv, request{"GET", tt.path, ""})
			if resp.StatusCode != tt.wantStatus {
				t.Fatalf("GET %s: status %d, want %d", tt.path, resp.StatusCode, tt.wantStatus)
			}
			if tt.wantStatus == 200 {
				if ct := resp.Header.Get("Content-Type"); ct != "text/markdown; charset=utf-8" {
					t.Errorf("Content-Type = %q, want text/markdown", ct)
				}
				if cd := resp.Header.Get("Content-Disposition"); cd != `attachment; filename="learning-path-user-1.md"` {
					t.Errorf("Content-Disposition = %q", cd)
				}
			}
			body := readAll(t, resp)
			for _, want := range tt.wantContains {
				if !strings.Contains(body, want) {
					t.Errorf("export lacks %q; got:\n%s", want, body)
				}
			}
			for _, bad := range tt.wantMissing {
				if strings.Contains(body, bad) {
					t.Errorf("export contains %q", bad)
				}
			}
		})
	}
}

func TestPathPageLinksTheExport(t *testing.T) {
	d, err := learnpath.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	srv := newServer(t, d)
	for _, r := range []request{
		{"PUT", "/api/users/1/goal", `{"kind": "stack", "skill_id": 52}`},
		{"POST", "/api/users/1/path", ""},
	} {
		if resp := do(t, srv, r); resp.StatusCode != 200 {
			t.Fatalf("setup %s %s: status %d", r.method, r.path, resp.StatusCode)
		}
	}
	if page := readAll(t, do(t, srv, request{"GET", "/users/1/path", ""})); !strings.Contains(page, `<a href="/users/1/path.md">Export as Markdown</a>`) {
		t.Errorf("path page has no export link")
	}
}
