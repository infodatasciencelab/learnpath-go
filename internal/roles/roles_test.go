package roles_test

import (
	"strings"
	"testing"

	"github.com/infodatasciencelab/learnpath-go/internal/roles"
	"github.com/infodatasciencelab/learnpath-go/internal/skills"
)

func testGraph(t *testing.T) *skills.Graph {
	t.Helper()
	g, err := skills.Parse([]byte(`[
  {"id": 7, "name": "JavaScript", "parent_id": null},
  {"id": 26, "name": "TypeScript", "parent_id": 7}
]`))
	if err != nil {
		t.Fatalf("skills.Parse: %v", err)
	}
	return g
}

func TestParse(t *testing.T) {
	g := testGraph(t)
	data := `[
  {"id": "ts-dev", "name": "TS Developer", "skills": [{"skill_id": 26, "min_level": 4}, {"skill_id": 7, "min_level": 3}]},
  {"id": "js-dev", "name": "JS Developer", "skills": [{"skill_id": 7, "min_level": 3}]}
]`
	got, err := roles.Parse([]byte(data), g)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(got) != 2 || got[0].ID != "ts-dev" || got[1].ID != "js-dev" {
		t.Fatalf("Parse = %+v, want ts-dev then js-dev", got)
	}
	if req := got[0].Skills[0]; req.SkillID != 26 || req.MinLevel != 4 {
		t.Errorf("first requirement = %+v, want TypeScript at 4", req)
	}

	for _, tt := range []struct {
		id     string
		wantOK bool
	}{{"js-dev", true}, {"ts-dev", true}, {"go-dev", false}, {"", false}} {
		r, ok := roles.Find(got, tt.id)
		if ok != tt.wantOK || (ok && r.ID != tt.id) {
			t.Errorf("Find(%q) = %q, %v; want ok=%v", tt.id, r.ID, ok, tt.wantOK)
		}
	}
}

func TestParseErrors(t *testing.T) {
	g := testGraph(t)
	role := func(id, name, skillsJSON string) string {
		return `[{"id": "` + id + `", "name": "` + name + `", "skills": ` + skillsJSON + `}]`
	}
	ok := `[{"skill_id": 7, "min_level": 3}]`

	tests := []struct {
		name    string
		data    string
		wantErr string
	}{
		{"invalid JSON", `[{`, "decode roles"},
		{"no roles", `[]`, "no roles"},
		{"unknown field", `[{"id": "a", "name": "A", "skils": []}]`, "unknown field"},
		{"empty id", role("", "A", ok), "not a lower-case slug"},
		{"upper-case id", role("Backend", "A", ok), "not a lower-case slug"},
		{"space in id", role("back end", "A", ok), "not a lower-case slug"},
		{"double hyphen", role("back--end", "A", ok), "not a lower-case slug"},
		{"trailing hyphen", role("back-", "A", ok), "not a lower-case slug"},
		{"duplicate id", `[{"id": "a", "name": "A", "skills": ` + ok + `}, {"id": "a", "name": "B", "skills": ` + ok + `}]`, "duplicate id"},
		{"empty name", role("a", " ", ok), "empty name"},
		{"no skills", role("a", "A", `[]`), "no skills"},
		{"unknown skill", role("a", "A", `[{"skill_id": 999, "min_level": 3}]`), "skill 999 does not exist"},
		{"skill twice", role("a", "A", `[{"skill_id": 7, "min_level": 3}, {"skill_id": 7, "min_level": 2}]`), "listed twice"},
		{"level too low", role("a", "A", `[{"skill_id": 7, "min_level": 0}]`), "level 0"},
		{"level too high", role("a", "A", `[{"skill_id": 7, "min_level": 6}]`), "level 6"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := roles.Parse([]byte(tt.data), g)
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("Parse error = %v, want it to contain %q", err, tt.wantErr)
			}
		})
	}
}
