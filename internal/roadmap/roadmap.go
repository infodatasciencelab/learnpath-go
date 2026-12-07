// Package roadmap turns a gap into a learning path: one step per skill, from
// the user's current level to the target, kept across goal changes by merging.
package roadmap

import (
	"cmp"
	"slices"

	"github.com/infodatasciencelab/learnpath-go/internal/gap"
	"github.com/infodatasciencelab/learnpath-go/internal/skills"
)

// Status is the state of a step.
type Status string

// Step states.
const (
	StatusTodo     Status = "todo"
	StatusDone     Status = "done"
	StatusObsolete Status = "obsolete" // no longer needed after a path change
)

// Step is one skill to learn, from level From to level Target.
type Step struct {
	SkillID int
	From    int
	Target  int
	Reason  gap.Reason
	Status  Status
}

// Changes summarises a merge. Every list holds skill ids, sorted.
type Changes struct {
	Added     []int // new steps, or obsolete steps needed again
	Obsoleted []int // todo steps no longer needed
	Kept      []int // todo steps still needed (From and Target refreshed)
	KeptDone  []int // done steps, never changed
	// DoneStillMissing lists done steps whose skill the gap needs again at a
	// higher level. The done step stays done; the gap still shows the skill.
	DoneStillMissing []int
}

// Merge applies the merge rule: done steps stay done, todo steps no longer in
// the gap become obsolete, new skills become todo steps, and todo steps still
// in the gap get the gap's current From and Target. It returns the new steps,
// sorted by skill id, and a summary. old is not modified.
func Merge(old []Step, missing []gap.Item) ([]Step, Changes) {
	need := make(map[int]gap.Item, len(missing))
	for _, it := range missing {
		need[it.SkillID] = it
	}
	ch := Changes{Added: []int{}, Obsoleted: []int{}, Kept: []int{}, KeptDone: []int{}, DoneStillMissing: []int{}}
	seen := make(map[int]bool, len(old))
	out := make([]Step, 0, len(old)+len(missing))

	for _, st := range old {
		seen[st.SkillID] = true
		it, needed := need[st.SkillID]
		switch {
		case st.Status == StatusDone:
			out = append(out, st)
			ch.KeptDone = append(ch.KeptDone, st.SkillID)
			if needed {
				ch.DoneStillMissing = append(ch.DoneStillMissing, st.SkillID)
			}
		case needed && st.Status == StatusObsolete:
			out = append(out, fromItem(it))
			ch.Added = append(ch.Added, st.SkillID)
		case needed:
			out = append(out, fromItem(it))
			ch.Kept = append(ch.Kept, st.SkillID)
		case st.Status == StatusTodo:
			st.Status = StatusObsolete
			out = append(out, st)
			ch.Obsoleted = append(ch.Obsoleted, st.SkillID)
		default: // obsolete and still not needed
			out = append(out, st)
		}
	}
	for _, it := range missing {
		if !seen[it.SkillID] {
			out = append(out, fromItem(it))
			ch.Added = append(ch.Added, it.SkillID)
		}
	}

	slices.SortFunc(out, func(a, b Step) int { return cmp.Compare(a.SkillID, b.SkillID) })
	for _, l := range [][]int{ch.Added, ch.Obsoleted, ch.Kept, ch.KeptDone, ch.DoneStillMissing} {
		slices.Sort(l)
	}
	return out, ch
}

func fromItem(it gap.Item) Step {
	return Step{SkillID: it.SkillID, From: it.Current, Target: it.Target, Reason: it.Reason, Status: StatusTodo}
}

// Order returns the steps in path order: topological (a step comes after the
// steps for its ancestors), then the largest missing level (Target - From)
// first, then the lowest skill id. It is Kahn's algorithm with that priority
// among the steps that are ready. steps is not modified.
func Order(g *skills.Graph, steps []Step) []Step {
	inPath := make(map[int]bool, len(steps))
	for _, st := range steps {
		inPath[st.SkillID] = true
	}
	// waitingOn counts the ancestors of each step that are also steps.
	waitingOn := make(map[int]int, len(steps))
	children := make(map[int][]int)
	for _, st := range steps {
		for _, anc := range g.Ancestors(st.SkillID) {
			if inPath[anc] {
				waitingOn[st.SkillID]++
				children[anc] = append(children[anc], st.SkillID)
			}
		}
	}
	byID := make(map[int]Step, len(steps))
	var ready []Step
	for _, st := range steps {
		byID[st.SkillID] = st
		if waitingOn[st.SkillID] == 0 {
			ready = append(ready, st)
		}
	}

	before := func(a, b Step) int {
		if c := cmp.Compare(b.Target-b.From, a.Target-a.From); c != 0 {
			return c // larger missing level first
		}
		return cmp.Compare(a.SkillID, b.SkillID)
	}
	out := make([]Step, 0, len(steps))
	for len(ready) > 0 {
		slices.SortFunc(ready, before)
		next := ready[0]
		ready = ready[1:]
		out = append(out, next)
		for _, child := range children[next.SkillID] {
			waitingOn[child]--
			if waitingOn[child] == 0 {
				ready = append(ready, byID[child])
			}
		}
	}
	return out
}

// Next returns the first todo step of an ordered path.
func Next(ordered []Step) (Step, bool) {
	for _, st := range ordered {
		if st.Status == StatusTodo {
			return st, true
		}
	}
	return Step{}, false
}
