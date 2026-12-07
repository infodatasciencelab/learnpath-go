// Package roles loads the target roles: named sets of skills, each with a
// minimum level.
package roles

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/infodatasciencelab/learnpath-go/internal/skills"
)

// Requirement is one skill a role needs, at MinLevel or above.
type Requirement struct {
	SkillID  int `json:"skill_id"`
	MinLevel int `json:"min_level"`
}

// Role is a target role. ID is a stable slug used in URLs and the API.
type Role struct {
	ID     string        `json:"id"`
	Name   string        `json:"name"`
	Skills []Requirement `json:"skills"`
}

// Parse decodes and validates roles.json against the skill graph. Roles keep
// the order of the file.
func Parse(data []byte, g *skills.Graph) ([]Role, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var list []Role
	if err := dec.Decode(&list); err != nil {
		return nil, fmt.Errorf("decode roles: %w", err)
	}
	if len(list) == 0 {
		return nil, fmt.Errorf("decode roles: no roles")
	}

	seen := make(map[string]bool, len(list))
	for _, r := range list {
		if !validSlug(r.ID) {
			return nil, fmt.Errorf("role %q: id %q is not a lower-case slug", r.Name, r.ID)
		}
		if seen[r.ID] {
			return nil, fmt.Errorf("role %q: duplicate id", r.ID)
		}
		seen[r.ID] = true
		if strings.TrimSpace(r.Name) == "" {
			return nil, fmt.Errorf("role %q: empty name", r.ID)
		}
		if err := checkRequirements(r, g); err != nil {
			return nil, err
		}
	}
	return list, nil
}

// Find returns the role with the given id.
func Find(rs []Role, id string) (Role, bool) {
	for _, r := range rs {
		if r.ID == id {
			return r, true
		}
	}
	return Role{}, false
}

func checkRequirements(r Role, g *skills.Graph) error {
	if len(r.Skills) == 0 {
		return fmt.Errorf("role %q: no skills", r.ID)
	}
	seen := make(map[int]bool, len(r.Skills))
	for _, req := range r.Skills {
		if _, ok := g.Skill(req.SkillID); !ok {
			return fmt.Errorf("role %q: skill %d does not exist", r.ID, req.SkillID)
		}
		if seen[req.SkillID] {
			return fmt.Errorf("role %q: skill %d listed twice", r.ID, req.SkillID)
		}
		seen[req.SkillID] = true
		if !skills.ValidLevel(req.MinLevel) {
			return fmt.Errorf("role %q: skill %d: level %d is not between %d and %d",
				r.ID, req.SkillID, req.MinLevel, skills.MinLevel, skills.MaxLevel)
		}
	}
	return nil
}

// validSlug accepts lower-case letters and digits in groups joined by single
// hyphens, such as "backend-go".
func validSlug(s string) bool {
	if s == "" || s[0] == '-' || s[len(s)-1] == '-' || strings.Contains(s, "--") {
		return false
	}
	for _, c := range s {
		if (c < 'a' || c > 'z') && (c < '0' || c > '9') && c != '-' {
			return false
		}
	}
	return true
}
