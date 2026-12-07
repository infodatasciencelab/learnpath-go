package learnpath_test

import (
	"slices"
	"testing"

	learnpath "github.com/infodatasciencelab/learnpath-go"
)

// TestLoad checks the real data files. Load itself fails on any role skill id
// or eval skill name missing from skills.json, and on any broken parent chain.
func TestLoad(t *testing.T) {
	d, err := learnpath.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	t.Run("skill graph", func(t *testing.T) {
		if d.Graph.Len() != 100 {
			t.Errorf("skills = %d, want 100", d.Graph.Len())
		}
		for _, s := range d.Graph.All() {
			anc := d.Graph.Ancestors(s.ID)
			if len(anc) == 0 {
				continue
			}
			if root, _ := d.Graph.Skill(anc[len(anc)-1]); !root.IsRoot() {
				t.Errorf("skill %d: chain %v does not end at a root", s.ID, anc)
			}
		}
	})

	t.Run("roles", func(t *testing.T) {
		var ids []string
		for _, r := range d.Roles {
			ids = append(ids, r.ID)
		}
		want := []string{"backend-go", "fullstack-ts", "cloud-devops", "ai-engineer"}
		if !slices.Equal(ids, want) {
			t.Errorf("role ids = %v, want %v", ids, want)
		}
	})

	t.Run("full-stack role asks JavaScript and Node.js at working level", func(t *testing.T) {
		for _, name := range []string{"JavaScript", "Node.js"} {
			s, ok := d.Graph.Lookup(name)
			if !ok {
				t.Fatalf("%s missing from skills.json", name)
			}
			if got := minLevel(t, d, "fullstack-ts", s.ID); got != 3 {
				t.Errorf("%s min level = %d, want 3", name, got)
			}
		}
	})

	t.Run("eval cases", func(t *testing.T) {
		implied := 0
		for _, c := range d.Cases {
			if c.Implied {
				implied++
			}
		}
		if len(d.Cases) != 12 {
			t.Errorf("cases = %d, want 12", len(d.Cases))
		}
		// CLAUDE.md: at least a third of the cases name no technology.
		if implied*3 < len(d.Cases) {
			t.Errorf("implied cases = %d of %d, want at least a third", implied, len(d.Cases))
		}
	})
}

func minLevel(t *testing.T, d learnpath.Data, roleID string, skillID int) int {
	t.Helper()
	for _, r := range d.Roles {
		if r.ID != roleID {
			continue
		}
		for _, req := range r.Skills {
			if req.SkillID == skillID {
				return req.MinLevel
			}
		}
	}
	t.Fatalf("role %q has no skill %d", roleID, skillID)
	return 0
}
