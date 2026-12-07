// Package gap computes which skills a user is missing for their goal.
package gap

import (
	"errors"
	"fmt"
	"slices"

	"github.com/infodatasciencelab/learnpath-go/internal/profile"
	"github.com/infodatasciencelab/learnpath-go/internal/roles"
	"github.com/infodatasciencelab/learnpath-go/internal/skills"
)

// StackLevel is the target level of a new-stack goal: working knowledge.
const StackLevel = 3

// Errors returned by Targets.
var (
	ErrNoGoal           = errors.New("user has no goal yet")
	ErrProjectNotPicked = errors.New("the skills for a project goal are not picked yet")
)

// Reason says why a skill is in the gap.
type Reason string

// The reasons a skill can be required.
const (
	ReasonGoal     Reason = "goal"     // required by the goal
	ReasonAncestor Reason = "ancestor" // parent (or further up) of a required skill
	ReasonManual   Reason = "manual"   // added by the user
)

// Item is one missing skill: the user is at Current (0 = not in the profile)
// and needs Target.
type Item struct {
	SkillID int
	Current int
	Target  int
	Reason  Reason
}

// Result is the gap: missing skills sorted by skill id, and every manual
// change (sorted by skill id) so each one can be shown and undone.
type Result struct {
	Missing []Item
	Manual  []profile.Override
}

// Targets returns the skills a goal requires, by skill id, with their level:
// a role's requirements, one stack skill at StackLevel, or the skills picked
// for a project (by the agent or its fallback).
func Targets(goal *profile.Goal, rs []roles.Role, picks []profile.GoalSkill) (map[int]int, error) {
	if goal == nil {
		return nil, ErrNoGoal
	}
	switch goal.Kind {
	case profile.GoalRole:
		role, ok := roles.Find(rs, goal.RoleID)
		if !ok {
			return nil, fmt.Errorf("role %q does not exist", goal.RoleID)
		}
		out := make(map[int]int, len(role.Skills))
		for _, req := range role.Skills {
			out[req.SkillID] = req.MinLevel
		}
		return out, nil
	case profile.GoalStack:
		return map[int]int{goal.SkillID: StackLevel}, nil
	case profile.GoalProject:
		if len(picks) == 0 {
			return nil, ErrProjectNotPicked
		}
		out := make(map[int]int, len(picks))
		for _, p := range picks {
			out[p.SkillID] = p.Level
		}
		return out, nil
	default:
		return nil, fmt.Errorf("goal kind %q is not known", goal.Kind)
	}
}

type target struct {
	level  int
	reason Reason
}

// Compute builds the gap from the goal's required skills and the profile:
//
//  1. goal skills at their required level;
//  2. manual additions, which replace the goal's level for that skill;
//  3. manual removals, which win over both;
//  4. ancestors of the skills that remain, at skills.AncestorLevel, never
//     lowering a higher requirement, never touching a manual addition and
//     never bringing back a removed skill.
//
// Ancestors come in only for skills that stay in the gap: a removed skill
// leaves no foundation step behind, and an ancestor stays only if a remaining
// skill needs it. A skill is missing when the user's level is below its target.
func Compute(g *skills.Graph, p profile.Profile, required map[int]int) Result {
	targets := make(map[int]target, len(required))
	for id, level := range required {
		targets[id] = target{level, ReasonGoal}
	}
	removed := make(map[int]bool)
	for _, o := range p.Overrides {
		if o.Remove {
			removed[o.SkillID] = true
		} else {
			targets[o.SkillID] = target{o.Level, ReasonManual}
		}
	}
	for id := range removed {
		delete(targets, id)
	}

	for _, id := range sortedKeys(targets) {
		for _, anc := range g.Ancestors(id) {
			cur, ok := targets[anc]
			switch {
			case removed[anc]:
				// the user removed it
			case ok && cur.reason == ReasonManual:
				// the user's choice stands
			case ok && cur.level >= skills.AncestorLevel:
				// already required at a higher level
			default:
				targets[anc] = target{skills.AncestorLevel, ReasonAncestor}
			}
		}
	}

	res := Result{Missing: []Item{}, Manual: slices.Clone(p.Overrides)}
	if res.Manual == nil {
		res.Manual = []profile.Override{}
	}
	for _, id := range sortedKeys(targets) {
		t := targets[id]
		if cur := p.Level(id); cur < t.level {
			res.Missing = append(res.Missing, Item{SkillID: id, Current: cur, Target: t.level, Reason: t.reason})
		}
	}
	slices.SortFunc(res.Manual, func(a, b profile.Override) int { return a.SkillID - b.SkillID })
	return res
}

func sortedKeys(m map[int]target) []int {
	keys := make([]int, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}
