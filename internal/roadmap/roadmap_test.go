package roadmap_test

import (
	"reflect"
	"testing"

	"github.com/infodatasciencelab/learnpath-go/internal/gap"
	"github.com/infodatasciencelab/learnpath-go/internal/roadmap"
	"github.com/infodatasciencelab/learnpath-go/internal/skills"
)

// Graph: JavaScript(7) -> Node.js(33) -> Next.js(113); JavaScript(7) ->
// TypeScript(26); SQL(92) -> PostgreSQL(14); Docker(13) on its own.
func testGraph(t *testing.T) *skills.Graph {
	t.Helper()
	g, err := skills.Parse([]byte(`[
  {"id": 7, "name": "JavaScript", "parent_id": null},
  {"id": 33, "name": "Node.js", "parent_id": 7},
  {"id": 113, "name": "Next.js", "parent_id": 33},
  {"id": 26, "name": "TypeScript", "parent_id": 7},
  {"id": 92, "name": "SQL", "parent_id": null},
  {"id": 14, "name": "PostgreSQL", "parent_id": 92},
  {"id": 13, "name": "Docker", "parent_id": null}
]`))
	if err != nil {
		t.Fatalf("skills.Parse: %v", err)
	}
	return g
}

func item(id, cur, target int) gap.Item {
	return gap.Item{SkillID: id, Current: cur, Target: target, Reason: gap.ReasonGoal}
}

func step(id, from, target int, s roadmap.Status) roadmap.Step {
	return roadmap.Step{SkillID: id, From: from, Target: target, Reason: gap.ReasonGoal, Status: s}
}

func TestMerge(t *testing.T) {
	const todo, done, obsolete = roadmap.StatusTodo, roadmap.StatusDone, roadmap.StatusObsolete
	none := []int{}
	tests := []struct {
		name        string
		old         []roadmap.Step
		missing     []gap.Item
		wantSteps   []roadmap.Step
		wantChanges roadmap.Changes
	}{
		{name: "first path: every missing skill is a new todo step",
			missing:   []gap.Item{item(14, 0, 3), item(13, 1, 3)},
			wantSteps: []roadmap.Step{step(13, 1, 3, todo), step(14, 0, 3, todo)},
			wantChanges: roadmap.Changes{Added: []int{13, 14}, Obsoleted: none, Kept: none,
				KeptDone: none, DoneStillMissing: none}},
		{name: "todo step no longer needed becomes obsolete",
			old:       []roadmap.Step{step(13, 0, 3, todo), step(14, 0, 3, todo)},
			missing:   []gap.Item{item(14, 0, 3)},
			wantSteps: []roadmap.Step{step(13, 0, 3, obsolete), step(14, 0, 3, todo)},
			wantChanges: roadmap.Changes{Added: none, Obsoleted: []int{13}, Kept: []int{14},
				KeptDone: none, DoneStillMissing: none}},
		{name: "done step stays done when no longer needed",
			old:       []roadmap.Step{step(13, 0, 3, done)},
			missing:   []gap.Item{},
			wantSteps: []roadmap.Step{step(13, 0, 3, done)},
			wantChanges: roadmap.Changes{Added: none, Obsoleted: none, Kept: none,
				KeptDone: []int{13}, DoneStillMissing: none}},
		{name: "done step needed at a higher level stays done and is reported",
			old:       []roadmap.Step{step(13, 0, 3, done)},
			missing:   []gap.Item{item(13, 3, 4)},
			wantSteps: []roadmap.Step{step(13, 0, 3, done)},
			wantChanges: roadmap.Changes{Added: none, Obsoleted: none, Kept: none,
				KeptDone: []int{13}, DoneStillMissing: []int{13}}},
		{name: "kept todo step takes the gap's current levels",
			old:       []roadmap.Step{step(14, 0, 3, todo)},
			missing:   []gap.Item{item(14, 1, 4)},
			wantSteps: []roadmap.Step{step(14, 1, 4, todo)},
			wantChanges: roadmap.Changes{Added: none, Obsoleted: none, Kept: []int{14},
				KeptDone: none, DoneStillMissing: none}},
		{name: "obsolete step needed again is added back as todo",
			old:       []roadmap.Step{step(13, 0, 3, obsolete)},
			missing:   []gap.Item{item(13, 0, 2)},
			wantSteps: []roadmap.Step{step(13, 0, 2, todo)},
			wantChanges: roadmap.Changes{Added: []int{13}, Obsoleted: none, Kept: none,
				KeptDone: none, DoneStillMissing: none}},
		{name: "obsolete step still not needed stays obsolete and is not reported",
			old:       []roadmap.Step{step(13, 0, 3, obsolete)},
			missing:   []gap.Item{},
			wantSteps: []roadmap.Step{step(13, 0, 3, obsolete)},
			wantChanges: roadmap.Changes{Added: none, Obsoleted: none, Kept: none,
				KeptDone: none, DoneStillMissing: none}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			oldCopy := append([]roadmap.Step(nil), tt.old...)
			steps, ch := roadmap.Merge(tt.old, tt.missing)
			if !reflect.DeepEqual(steps, tt.wantSteps) {
				t.Errorf("steps = %+v\nwant    %+v", steps, tt.wantSteps)
			}
			if !reflect.DeepEqual(ch, tt.wantChanges) {
				t.Errorf("changes = %+v\nwant      %+v", ch, tt.wantChanges)
			}
			if !reflect.DeepEqual(tt.old, oldCopy) {
				t.Errorf("Merge modified its input: %+v", tt.old)
			}
		})
	}
}

func TestOrder(t *testing.T) {
	g := testGraph(t)
	ids := func(steps []roadmap.Step) []int {
		out := []int{}
		for _, s := range steps {
			out = append(out, s.SkillID)
		}
		return out
	}
	tests := []struct {
		name  string
		steps []roadmap.Step
		want  []int
	}{
		{name: "parents come before children even with a smaller gap",
			steps: []roadmap.Step{step(113, 0, 5, roadmap.StatusTodo), step(33, 1, 2, roadmap.StatusTodo), step(7, 1, 2, roadmap.StatusTodo)},
			want:  []int{7, 33, 113}},
		{name: "among ready steps the largest missing level goes first",
			steps: []roadmap.Step{step(13, 2, 3, roadmap.StatusTodo), step(92, 0, 2, roadmap.StatusTodo), step(26, 0, 4, roadmap.StatusTodo)},
			want:  []int{26, 92, 13}},
		{name: "ties go to the lowest skill id",
			steps: []roadmap.Step{step(92, 0, 2, roadmap.StatusTodo), step(13, 0, 2, roadmap.StatusTodo)},
			want:  []int{13, 92}},
		{name: "a child waits for a grandparent in the path when the parent is not",
			steps: []roadmap.Step{step(113, 0, 4, roadmap.StatusTodo), step(7, 0, 2, roadmap.StatusTodo), step(13, 0, 3, roadmap.StatusTodo)},
			want:  []int{13, 7, 113}},
		{name: "a child becomes ready and then competes on its gap",
			steps: []roadmap.Step{step(92, 0, 2, roadmap.StatusTodo), step(14, 0, 4, roadmap.StatusTodo), step(13, 0, 3, roadmap.StatusTodo)},
			want:  []int{13, 92, 14}},
		{name: "empty path", steps: nil, want: []int{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ids(roadmap.Order(g, tt.steps)); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Order = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestNext(t *testing.T) {
	tests := []struct {
		name   string
		steps  []roadmap.Step
		wantID int
		wantOK bool
	}{
		{"first todo after done and obsolete steps",
			[]roadmap.Step{step(7, 0, 2, roadmap.StatusDone), step(33, 0, 2, roadmap.StatusObsolete), step(113, 0, 3, roadmap.StatusTodo)},
			113, true},
		{"nothing left to do", []roadmap.Step{step(7, 0, 2, roadmap.StatusDone)}, 0, false},
		{"empty path", nil, 0, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := roadmap.Next(tt.steps)
			if ok != tt.wantOK || got.SkillID != tt.wantID {
				t.Errorf("Next = %d, %v; want %d, %v", got.SkillID, ok, tt.wantID, tt.wantOK)
			}
		})
	}
}
