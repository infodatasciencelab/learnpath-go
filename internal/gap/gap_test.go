package gap_test

import (
	"errors"
	"reflect"
	"testing"

	"github.com/infodatasciencelab/learnpath-go/internal/gap"
	"github.com/infodatasciencelab/learnpath-go/internal/profile"
	"github.com/infodatasciencelab/learnpath-go/internal/roles"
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

func TestTargets(t *testing.T) {
	rs := []roles.Role{{ID: "web", Name: "Web", Skills: []roles.Requirement{{SkillID: 113, MinLevel: 3}, {SkillID: 14, MinLevel: 2}}}}
	picks := []profile.GoalSkill{{SkillID: 13, Level: 3, Source: "llm"}, {SkillID: 14, Level: 2, Source: "llm"}}
	project := &profile.Goal{Kind: profile.GoalProject, Project: "a shop"}
	tests := []struct {
		name    string
		goal    *profile.Goal
		picks   []profile.GoalSkill
		want    map[int]int
		wantErr error
	}{
		{"role", &profile.Goal{Kind: profile.GoalRole, RoleID: "web"}, nil, map[int]int{113: 3, 14: 2}, nil},
		{"stack", &profile.Goal{Kind: profile.GoalStack, SkillID: 13}, nil, map[int]int{13: gap.StackLevel}, nil},
		{"project with picks", project, picks, map[int]int{13: 3, 14: 2}, nil},
		{"project not picked yet", project, nil, nil, gap.ErrProjectNotPicked},
		{"picks are ignored for a role", &profile.Goal{Kind: profile.GoalRole, RoleID: "web"}, picks, map[int]int{113: 3, 14: 2}, nil},
		{"no goal", nil, nil, nil, gap.ErrNoGoal},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := gap.Targets(tt.goal, rs, tt.picks)
			if !errors.Is(err, tt.wantErr) || !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Targets = %v, %v; want %v, %v", got, err, tt.want, tt.wantErr)
			}
		})
	}
	if _, err := gap.Targets(&profile.Goal{Kind: profile.GoalRole, RoleID: "gone"}, rs, nil); err == nil {
		t.Error("Targets with an unknown role: want an error")
	}
}

func TestCompute(t *testing.T) {
	g := testGraph(t)
	add := func(id, level int) profile.Override { return profile.Override{SkillID: id, Level: level} }
	remove := func(id int) profile.Override { return profile.Override{SkillID: id, Remove: true} }
	have := func(id, level int) profile.SkillLevel { return profile.SkillLevel{SkillID: id, Level: level} }
	item := func(id, cur, target int, r gap.Reason) gap.Item {
		return gap.Item{SkillID: id, Current: cur, Target: target, Reason: r}
	}

	tests := []struct {
		name      string
		required  map[int]int
		skills    []profile.SkillLevel
		overrides []profile.Override
		want      []gap.Item
	}{
		{name: "goal skill and its ancestors at level 2",
			required: map[int]int{113: 3},
			want: []gap.Item{item(7, 0, 2, gap.ReasonAncestor), item(33, 0, 2, gap.ReasonAncestor),
				item(113, 0, 3, gap.ReasonGoal)}},
		{name: "skills already at level are not missing",
			required: map[int]int{113: 3},
			skills:   []profile.SkillLevel{have(7, 4), have(33, 2), have(113, 3)},
			want:     []gap.Item{}},
		{name: "a skill below target shows its current level",
			required: map[int]int{14: 3},
			skills:   []profile.SkillLevel{have(92, 2), have(14, 1)},
			want:     []gap.Item{item(14, 1, 3, gap.ReasonGoal)}},
		{name: "an ancestor never lowers a higher goal level",
			required: map[int]int{26: 4, 7: 3},
			want:     []gap.Item{item(7, 0, 3, gap.ReasonGoal), item(26, 0, 4, gap.ReasonGoal)}},
		{name: "an ancestor raises a goal level below 2",
			required: map[int]int{26: 4, 7: 1},
			want:     []gap.Item{item(7, 0, 2, gap.ReasonAncestor), item(26, 0, 4, gap.ReasonGoal)}},
		{name: "manual addition brings its ancestors",
			required:  map[int]int{13: 3},
			overrides: []profile.Override{add(14, 3)},
			want: []gap.Item{item(13, 0, 3, gap.ReasonGoal), item(14, 0, 3, gap.ReasonManual),
				item(92, 0, 2, gap.ReasonAncestor)}},
		{name: "manual addition replaces the goal level, even lower",
			required:  map[int]int{13: 4},
			overrides: []profile.Override{add(13, 2)},
			want:      []gap.Item{item(13, 0, 2, gap.ReasonManual)}},
		{name: "manual addition of an ancestor is not raised or lowered",
			required:  map[int]int{26: 4},
			overrides: []profile.Override{add(7, 1)},
			want:      []gap.Item{item(7, 0, 1, gap.ReasonManual), item(26, 0, 4, gap.ReasonGoal)}},
		{name: "manual removal of a goal skill drops the ancestors only it needed",
			required:  map[int]int{113: 3, 13: 3},
			overrides: []profile.Override{remove(113)},
			want:      []gap.Item{item(13, 0, 3, gap.ReasonGoal)}},
		{name: "an ancestor stays if a remaining skill needs it",
			required:  map[int]int{113: 3, 26: 4},
			overrides: []profile.Override{remove(113)},
			want:      []gap.Item{item(7, 0, 2, gap.ReasonAncestor), item(26, 0, 4, gap.ReasonGoal)}},
		{name: "manual removal of an ancestor wins",
			required:  map[int]int{113: 3},
			overrides: []profile.Override{remove(7)},
			want:      []gap.Item{item(33, 0, 2, gap.ReasonAncestor), item(113, 0, 3, gap.ReasonGoal)}},
		{name: "manual changes for skills outside the goal still apply",
			required:  map[int]int{13: 3},
			overrides: []profile.Override{remove(14), add(92, 2)},
			want:      []gap.Item{item(13, 0, 3, gap.ReasonGoal), item(92, 0, 2, gap.ReasonManual)}},
		{name: "no goal skills, only manual ones",
			required:  map[int]int{},
			overrides: []profile.Override{add(13, 2)},
			want:      []gap.Item{item(13, 0, 2, gap.ReasonManual)}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := profile.Profile{ID: 1, Skills: tt.skills, Overrides: tt.overrides}
			got := gap.Compute(g, p, tt.required)
			if !reflect.DeepEqual(got.Missing, tt.want) {
				t.Errorf("Missing = %+v\nwant      %+v", got.Missing, tt.want)
			}
		})
	}
}

func TestComputeListsEveryManualChange(t *testing.T) {
	g := testGraph(t)
	p := profile.Profile{ID: 1, Overrides: []profile.Override{
		{SkillID: 92, Level: 2}, {SkillID: 13, Remove: true},
	}}
	got := gap.Compute(g, p, map[int]int{})
	want := []profile.Override{{SkillID: 13, Remove: true}, {SkillID: 92, Level: 2}}
	if !reflect.DeepEqual(got.Manual, want) {
		t.Errorf("Manual = %+v, want %+v (sorted by skill id)", got.Manual, want)
	}
	if p.Overrides[0].SkillID != 92 {
		t.Error("Compute reordered the profile's overrides in place")
	}

	if empty := gap.Compute(g, profile.Profile{}, map[int]int{}); empty.Manual == nil || empty.Missing == nil {
		t.Errorf("empty result has nil slices: %+v", empty)
	}
}
