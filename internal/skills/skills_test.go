package skills_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/infodatasciencelab/learnpath-go/internal/skills"
)

// small graph: JavaScript -> Node.js -> Next.js, and a separate root SQL.
const smallGraph = `[
  {"id": 7, "name": "JavaScript", "parent_id": null},
  {"id": 33, "name": "Node.js", "parent_id": 7},
  {"id": 113, "name": "Next.js", "parent_id": 33},
  {"id": 92, "name": "SQL", "parent_id": null}
]`

func mustParse(t *testing.T, data string) *skills.Graph {
	t.Helper()
	g, err := skills.Parse([]byte(data))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	return g
}

func TestParseErrors(t *testing.T) {
	tests := []struct {
		name    string
		data    string
		wantErr string
	}{
		{"invalid JSON", `[{`, "decode skills"},
		{"no skills", `[]`, "no skills"},
		{"zero id", `[{"id": 0, "name": "A", "parent_id": null}]`, "not positive"},
		{"empty name", `[{"id": 1, "name": " ", "parent_id": null}]`, "empty name"},
		{"zero parent id", `[{"id": 1, "name": "A", "parent_id": 0}]`, "parent id 0"},
		{"duplicate id", `[{"id": 1, "name": "A", "parent_id": null}, {"id": 1, "name": "B", "parent_id": null}]`, "duplicate id"},
		{"duplicate name ignoring case", `[{"id": 1, "name": "Go", "parent_id": null}, {"id": 2, "name": "go", "parent_id": null}]`, "share the name"},
		{"missing parent", `[{"id": 1, "name": "A", "parent_id": 9}]`, "parent 9 does not exist"},
		{"self parent", `[{"id": 1, "name": "A", "parent_id": 1}]`, "cycle"},
		{"cycle", `[{"id": 1, "name": "A", "parent_id": 2}, {"id": 2, "name": "B", "parent_id": 1}]`, "cycle"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := skills.Parse([]byte(tt.data))
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("Parse error = %v, want it to contain %q", err, tt.wantErr)
			}
		})
	}
}

func TestAncestors(t *testing.T) {
	g := mustParse(t, smallGraph)
	tests := []struct {
		name string
		id   int
		want []int
	}{
		{"two levels", 113, []int{33, 7}},
		{"one level", 33, []int{7}},
		{"root", 7, nil},
		{"unknown id", 999, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := g.Ancestors(tt.id); !slices.Equal(got, tt.want) {
				t.Errorf("Ancestors(%d) = %v, want %v", tt.id, got, tt.want)
			}
		})
	}
}

func TestLookup(t *testing.T) {
	g := mustParse(t, smallGraph)
	tests := []struct {
		name   string
		input  string
		wantID int
		wantOK bool
	}{
		{"exact", "Node.js", 33, true},
		{"other case and spaces", "  node.JS ", 33, true},
		{"unknown", "Kafka", 0, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, ok := g.Lookup(tt.input)
			if ok != tt.wantOK || s.ID != tt.wantID {
				t.Errorf("Lookup(%q) = %d, %v; want %d, %v", tt.input, s.ID, ok, tt.wantID, tt.wantOK)
			}
		})
	}
}

func TestSkillAndAll(t *testing.T) {
	g := mustParse(t, smallGraph)

	if g.Len() != 4 {
		t.Errorf("Len() = %d, want 4", g.Len())
	}
	s, ok := g.Skill(113)
	if !ok || s.Name != "Next.js" || s.ParentID != 33 || s.IsRoot() {
		t.Errorf("Skill(113) = %+v, %v", s, ok)
	}
	if s, _ := g.Skill(7); !s.IsRoot() {
		t.Errorf("Skill(7) should be a root, got %+v", s)
	}

	var ids []int
	for _, s := range g.All() {
		ids = append(ids, s.ID)
	}
	if want := []int{7, 33, 92, 113}; !slices.Equal(ids, want) {
		t.Errorf("All() ids = %v, want %v", ids, want)
	}
}

func TestLevels(t *testing.T) {
	tests := []struct {
		level int
		valid bool
		name  string
	}{
		{0, false, ""},
		{1, true, "aware"},
		{2, true, "basic"},
		{3, true, "working"},
		{4, true, "advanced"},
		{5, true, "expert"},
		{6, false, ""},
	}
	for _, tt := range tests {
		if got := skills.ValidLevel(tt.level); got != tt.valid {
			t.Errorf("ValidLevel(%d) = %v, want %v", tt.level, got, tt.valid)
		}
		if got := skills.LevelName(tt.level); got != tt.name {
			t.Errorf("LevelName(%d) = %q, want %q", tt.level, got, tt.name)
		}
	}
}
