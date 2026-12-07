// Package skills loads the Proxify skill graph and answers questions about it:
// lookups by id or name, and the ancestors of a skill.
package skills

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// Skill levels run from MinLevel (aware) to MaxLevel (expert).
const (
	MinLevel = 1
	MaxLevel = 5
	// AncestorLevel is the level required for every ancestor of a required skill.
	AncestorLevel = 2
)

// ValidLevel reports whether level is between MinLevel and MaxLevel.
func ValidLevel(level int) bool {
	return level >= MinLevel && level <= MaxLevel
}

// LevelName returns the label of a level, or "" if the level is not valid.
func LevelName(level int) string {
	switch level {
	case 1:
		return "aware"
	case 2:
		return "basic"
	case 3:
		return "working"
	case 4:
		return "advanced"
	case 5:
		return "expert"
	default:
		return ""
	}
}

// Skill is one node of the graph. ParentID is 0 for a root skill.
type Skill struct {
	ID       int    `json:"id"`
	Name     string `json:"name"`
	ParentID int    `json:"parent_id,omitempty"`
}

// IsRoot reports whether the skill has no parent.
func (s Skill) IsRoot() bool { return s.ParentID == 0 }

// Graph is the parsed skill graph. It is read-only after Parse.
type Graph struct {
	byID   map[int]Skill
	byName map[string]int // lower-cased name -> id
	ids    []int          // sorted
}

// rawSkill mirrors skills.json, where a root has "parent_id": null.
type rawSkill struct {
	ID       int    `json:"id"`
	Name     string `json:"name"`
	ParentID *int   `json:"parent_id"`
}

// Parse decodes and validates skills.json: ids are positive and unique, names
// are unique ignoring case, every parent exists and no parent chain has a cycle.
func Parse(data []byte) (*Graph, error) {
	var raw []rawSkill
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("decode skills: %w", err)
	}
	if len(raw) == 0 {
		return nil, fmt.Errorf("decode skills: no skills")
	}

	g := &Graph{
		byID:   make(map[int]Skill, len(raw)),
		byName: make(map[string]int, len(raw)),
		ids:    make([]int, 0, len(raw)),
	}
	for _, r := range raw {
		name := strings.TrimSpace(r.Name)
		switch {
		case r.ID <= 0:
			return nil, fmt.Errorf("skill %q: id %d is not positive", r.Name, r.ID)
		case name == "":
			return nil, fmt.Errorf("skill %d: empty name", r.ID)
		case r.ParentID != nil && *r.ParentID <= 0:
			return nil, fmt.Errorf("skill %d: parent id %d is not positive", r.ID, *r.ParentID)
		}
		if _, dup := g.byID[r.ID]; dup {
			return nil, fmt.Errorf("skill %d: duplicate id", r.ID)
		}
		key := strings.ToLower(name)
		if other, dup := g.byName[key]; dup {
			return nil, fmt.Errorf("skills %d and %d share the name %q", other, r.ID, name)
		}

		s := Skill{ID: r.ID, Name: name}
		if r.ParentID != nil {
			s.ParentID = *r.ParentID
		}
		g.byID[s.ID] = s
		g.byName[key] = s.ID
		g.ids = append(g.ids, s.ID)
	}
	slices.Sort(g.ids)

	for _, id := range g.ids {
		if err := g.checkChain(id); err != nil {
			return nil, err
		}
	}
	return g, nil
}

// checkChain follows the parents of id up to a root and fails on a missing
// parent or a cycle.
func (g *Graph) checkChain(id int) error {
	seen := map[int]bool{id: true}
	for cur := g.byID[id]; !cur.IsRoot(); {
		parent, ok := g.byID[cur.ParentID]
		if !ok {
			return fmt.Errorf("skill %d: parent %d does not exist", cur.ID, cur.ParentID)
		}
		if seen[parent.ID] {
			return fmt.Errorf("skill %d: parent chain has a cycle at %d", id, parent.ID)
		}
		seen[parent.ID] = true
		cur = parent
	}
	return nil
}

// Len returns the number of skills.
func (g *Graph) Len() int { return len(g.ids) }

// Skill returns the skill with the given id.
func (g *Graph) Skill(id int) (Skill, bool) {
	s, ok := g.byID[id]
	return s, ok
}

// Lookup finds a skill by name, ignoring case and surrounding spaces.
func (g *Graph) Lookup(name string) (Skill, bool) {
	id, ok := g.byName[strings.ToLower(strings.TrimSpace(name))]
	if !ok {
		return Skill{}, false
	}
	return g.byID[id], true
}

// Ancestors returns the ids of the parent, grandparent and so on of a skill,
// nearest first. It returns nil for a root or an unknown id.
func (g *Graph) Ancestors(id int) []int {
	var out []int
	for cur, ok := g.byID[id]; ok && !cur.IsRoot(); cur, ok = g.byID[cur.ParentID] {
		out = append(out, cur.ParentID)
	}
	return out
}

// All returns every skill, sorted by id.
func (g *Graph) All() []Skill {
	out := make([]Skill, 0, len(g.ids))
	for _, id := range g.ids {
		out = append(out, g.byID[id])
	}
	return out
}
