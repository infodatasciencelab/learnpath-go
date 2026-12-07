// Package profile defines a user's skill profile and goal, and validates them
// against the skill graph and the roles.
package profile

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/infodatasciencelab/learnpath-go/internal/roles"
	"github.com/infodatasciencelab/learnpath-go/internal/skills"
)

// Limits on user input.
const (
	MaxNameLen    = 100  // characters
	MaxProjectLen = 2000 // characters
	MaxYears      = 60
)

// SkillLevel is one skill in a profile. Years is 0 when not given.
type SkillLevel struct {
	SkillID int
	Level   int
	Years   int
}

// GoalKind says what a goal points at.
type GoalKind string

// The three kinds of goal.
const (
	GoalRole    GoalKind = "role"    // a target role from roles.json: RoleID
	GoalProject GoalKind = "project" // a project described in free text: Project
	GoalStack   GoalKind = "stack"   // a new stack, given by its skill: SkillID
)

// Goal is the user's single goal. Only the field that matches Kind is set.
type Goal struct {
	Kind    GoalKind
	RoleID  string
	Project string
	SkillID int
}

// Override is a manual change to the gap: add a skill at Level, or remove a
// skill (Remove true, Level 0). Overrides belong to the user, not to the goal,
// so they survive a goal change until the user undoes them.
type Override struct {
	SkillID int
	Remove  bool
	Level   int
}

// GoalSkill is a skill picked for a project goal, at Level, with the reason
// and the source of the pick ("llm" or "fallback").
type GoalSkill struct {
	SkillID int
	Level   int
	Reason  string
	Source  string
}

// Profile is a user with their skills, manual gap changes and project picks
// (all sorted by skill id) and their optional goal.
type Profile struct {
	ID        int64
	Name      string
	Skills    []SkillLevel
	Overrides []Override
	Goal      *Goal
	Picks     []GoalSkill // only for a project goal; cleared when the goal changes
}

// Level returns the user's level in a skill, or 0 if the skill is not in the
// profile.
func (p Profile) Level(skillID int) int {
	for _, s := range p.Skills {
		if s.SkillID == skillID {
			return s.Level
		}
	}
	return 0
}

// CleanName trims a user name and checks that it is not empty or too long.
func CleanName(name string) (string, error) {
	name = strings.TrimSpace(name)
	switch {
	case name == "":
		return "", fmt.Errorf("name is empty")
	case utf8.RuneCountInString(name) > MaxNameLen:
		return "", fmt.Errorf("name is longer than %d characters", MaxNameLen)
	}
	return name, nil
}

// CheckLevel checks the level and years of a profile skill. Whether the skill
// exists is checked separately, because the API answers that with 404.
func CheckLevel(level, years int) error {
	if !skills.ValidLevel(level) {
		return fmt.Errorf("level %d is not between %d and %d", level, skills.MinLevel, skills.MaxLevel)
	}
	if years < 0 || years > MaxYears {
		return fmt.Errorf("years %d is not between 0 and %d", years, MaxYears)
	}
	return nil
}

// CheckOverride checks a manual gap change: an addition needs a valid level,
// a removal must not carry one.
func CheckOverride(o Override) error {
	if o.Remove {
		if o.Level != 0 {
			return fmt.Errorf("a removal has no level, got %d", o.Level)
		}
		return nil
	}
	if !skills.ValidLevel(o.Level) {
		return fmt.Errorf("level %d is not between %d and %d", o.Level, skills.MinLevel, skills.MaxLevel)
	}
	return nil
}

// Clean validates a goal and returns it with only the field for its kind set
// and the project text trimmed.
func (g Goal) Clean(graph *skills.Graph, rs []roles.Role) (Goal, error) {
	switch g.Kind {
	case GoalRole:
		if _, ok := roles.Find(rs, g.RoleID); !ok {
			return Goal{}, fmt.Errorf("role %q does not exist", g.RoleID)
		}
		return Goal{Kind: GoalRole, RoleID: g.RoleID}, nil
	case GoalProject:
		p := strings.TrimSpace(g.Project)
		switch {
		case p == "":
			return Goal{}, fmt.Errorf("project is empty")
		case utf8.RuneCountInString(p) > MaxProjectLen:
			return Goal{}, fmt.Errorf("project is longer than %d characters", MaxProjectLen)
		}
		return Goal{Kind: GoalProject, Project: p}, nil
	case GoalStack:
		if _, ok := graph.Skill(g.SkillID); !ok {
			return Goal{}, fmt.Errorf("skill %d does not exist", g.SkillID)
		}
		return Goal{Kind: GoalStack, SkillID: g.SkillID}, nil
	default:
		return Goal{}, fmt.Errorf("goal kind %q is not one of role, project, stack", g.Kind)
	}
}
