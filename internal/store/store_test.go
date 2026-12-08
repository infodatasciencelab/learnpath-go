package store_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/infodatasciencelab/learnpath-go/internal/gap"
	"github.com/infodatasciencelab/learnpath-go/internal/profile"
	"github.com/infodatasciencelab/learnpath-go/internal/roadmap"
	"github.com/infodatasciencelab/learnpath-go/internal/store"
)

func openMemory(t *testing.T) *store.Store {
	t.Helper()
	s, err := store.Open(context.Background(), ":memory:")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

// Each case starts from a fresh store holding one user, "Ada", and applies its
// own operations, so it passes when run on its own.
func TestProfileRoundTrip(t *testing.T) {
	ctx := context.Background()
	python4 := profile.SkillLevel{SkillID: 75, Level: 4, Years: 8}
	golang1 := profile.SkillLevel{SkillID: 52, Level: 1}
	roleGoal := profile.Goal{Kind: profile.GoalRole, RoleID: "backend-go"}
	projectGoal := profile.Goal{Kind: profile.GoalProject, Project: "a chat server"}

	addDocker := profile.Override{SkillID: 13, Level: 3}
	removeGit := profile.Override{SkillID: 233, Remove: true}
	pickGo := profile.GoalSkill{SkillID: 52, Level: 4, Reason: "Server in Go.", Source: "llm"}
	pickRedis := profile.GoalSkill{SkillID: 19, Level: 2, Reason: "Presence.", Source: "llm"}

	tests := []struct {
		name          string
		ops           func(s *store.Store, id int64) error
		wantSkills    []profile.SkillLevel
		wantOverrides []profile.Override // nil means none
		wantGoal      *profile.Goal
		wantPicks     []profile.GoalSkill // nil means none
	}{
		{name: "new user is empty",
			ops:        func(*store.Store, int64) error { return nil },
			wantSkills: []profile.SkillLevel{}},
		{name: "skills come back sorted by id",
			ops: func(s *store.Store, id int64) error {
				return errors.Join(s.SetSkill(ctx, id, python4), s.SetSkill(ctx, id, golang1))
			},
			wantSkills: []profile.SkillLevel{golang1, python4}},
		{name: "setting a skill again updates it",
			ops: func(s *store.Store, id int64) error {
				return errors.Join(s.SetSkill(ctx, id, golang1),
					s.SetSkill(ctx, id, profile.SkillLevel{SkillID: 52, Level: 2, Years: 1}))
			},
			wantSkills: []profile.SkillLevel{{SkillID: 52, Level: 2, Years: 1}}},
		{name: "delete removes only that skill",
			ops: func(s *store.Store, id int64) error {
				return errors.Join(s.SetSkill(ctx, id, python4), s.SetSkill(ctx, id, golang1),
					s.DeleteSkill(ctx, id, 75))
			},
			wantSkills: []profile.SkillLevel{golang1}},
		{name: "deleting a missing skill is fine",
			ops: func(s *store.Store, id int64) error {
				return errors.Join(s.SetSkill(ctx, id, golang1), s.DeleteSkill(ctx, id, 999))
			},
			wantSkills: []profile.SkillLevel{golang1}},
		{name: "set a goal",
			ops:        func(s *store.Store, id int64) error { return s.SetGoal(ctx, id, roleGoal) },
			wantSkills: []profile.SkillLevel{}, wantGoal: &roleGoal},
		{name: "a new goal replaces the old one",
			ops: func(s *store.Store, id int64) error {
				return errors.Join(s.SetGoal(ctx, id, roleGoal), s.SetGoal(ctx, id, projectGoal))
			},
			wantSkills: []profile.SkillLevel{}, wantGoal: &projectGoal},
		{name: "gap changes come back sorted by id",
			ops: func(s *store.Store, id int64) error {
				return errors.Join(s.SetOverride(ctx, id, removeGit), s.SetOverride(ctx, id, addDocker))
			},
			wantSkills: []profile.SkillLevel{}, wantOverrides: []profile.Override{addDocker, removeGit}},
		{name: "a removal replaces an addition for the same skill",
			ops: func(s *store.Store, id int64) error {
				return errors.Join(s.SetOverride(ctx, id, addDocker),
					s.SetOverride(ctx, id, profile.Override{SkillID: 13, Remove: true}))
			},
			wantSkills: []profile.SkillLevel{}, wantOverrides: []profile.Override{{SkillID: 13, Remove: true}}},
		{name: "undo removes only that gap change",
			ops: func(s *store.Store, id int64) error {
				return errors.Join(s.SetOverride(ctx, id, addDocker), s.SetOverride(ctx, id, removeGit),
					s.DeleteOverride(ctx, id, 13))
			},
			wantSkills: []profile.SkillLevel{}, wantOverrides: []profile.Override{removeGit}},
		{name: "undoing a missing gap change is fine",
			ops:        func(s *store.Store, id int64) error { return s.DeleteOverride(ctx, id, 13) },
			wantSkills: []profile.SkillLevel{}},
		{name: "gap changes survive a goal change",
			ops: func(s *store.Store, id int64) error {
				return errors.Join(s.SetGoal(ctx, id, roleGoal), s.SetOverride(ctx, id, addDocker),
					s.SetGoal(ctx, id, projectGoal))
			},
			wantSkills: []profile.SkillLevel{}, wantOverrides: []profile.Override{addDocker}, wantGoal: &projectGoal},
		{name: "picks come back sorted by skill id",
			ops: func(s *store.Store, id int64) error {
				return errors.Join(s.SetGoal(ctx, id, projectGoal), s.SetPicks(ctx, id, []profile.GoalSkill{pickGo, pickRedis}))
			},
			wantSkills: []profile.SkillLevel{}, wantGoal: &projectGoal, wantPicks: []profile.GoalSkill{pickRedis, pickGo}},
		{name: "setting picks replaces the old ones",
			ops: func(s *store.Store, id int64) error {
				return errors.Join(s.SetGoal(ctx, id, projectGoal),
					s.SetPicks(ctx, id, []profile.GoalSkill{pickRedis, pickGo}), s.SetPicks(ctx, id, []profile.GoalSkill{pickGo}))
			},
			wantSkills: []profile.SkillLevel{}, wantGoal: &projectGoal, wantPicks: []profile.GoalSkill{pickGo}},
		{name: "a goal change clears the picks",
			ops: func(s *store.Store, id int64) error {
				return errors.Join(s.SetGoal(ctx, id, projectGoal), s.SetPicks(ctx, id, []profile.GoalSkill{pickGo}),
					s.SetGoal(ctx, id, roleGoal))
			},
			wantSkills: []profile.SkillLevel{}, wantGoal: &roleGoal},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := openMemory(t)
			id, err := s.CreateUser(ctx, "Ada")
			if err != nil {
				t.Fatalf("CreateUser: %v", err)
			}
			if err := tt.ops(s, id); err != nil {
				t.Fatalf("ops: %v", err)
			}
			got, err := s.Profile(ctx, id)
			if err != nil {
				t.Fatalf("Profile: %v", err)
			}
			wantOverrides := tt.wantOverrides
			if wantOverrides == nil {
				wantOverrides = []profile.Override{}
			}
			wantPicks := tt.wantPicks
			if wantPicks == nil {
				wantPicks = []profile.GoalSkill{}
			}
			want := profile.Profile{ID: id, Name: "Ada", Skills: tt.wantSkills, Overrides: wantOverrides,
				Goal: tt.wantGoal, Picks: wantPicks}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("Profile = %+v (goal %+v)\nwant      %+v (goal %+v)", got, got.Goal, want, want.Goal)
			}
		})
	}
}

// Each case starts from a fresh store holding one user, "Ada".
func TestPath(t *testing.T) {
	ctx := context.Background()
	step := func(id, from, target int, s roadmap.Status) roadmap.Step {
		return roadmap.Step{SkillID: id, From: from, Target: target, Reason: gap.ReasonGoal, Status: s}
	}
	docker := step(13, 1, 3, roadmap.StatusTodo)
	postgres := step(14, 0, 3, roadmap.StatusTodo)

	tests := []struct {
		name       string
		ops        func(s *store.Store, id int64) error
		wantErr    error
		wantSteps  []roadmap.Step
		wantSkills []profile.SkillLevel
	}{
		{name: "no path yet",
			ops:        func(*store.Store, int64) error { return nil },
			wantSteps:  []roadmap.Step{},
			wantSkills: []profile.SkillLevel{}},
		{name: "saved steps come back sorted by skill id",
			ops:        func(s *store.Store, id int64) error { return s.SavePath(ctx, id, []roadmap.Step{postgres, docker}) },
			wantSteps:  []roadmap.Step{docker, postgres},
			wantSkills: []profile.SkillLevel{}},
		{name: "saving replaces the whole path",
			ops: func(s *store.Store, id int64) error {
				return errors.Join(s.SavePath(ctx, id, []roadmap.Step{docker, postgres}), s.SavePath(ctx, id, []roadmap.Step{postgres}))
			},
			wantSteps:  []roadmap.Step{postgres},
			wantSkills: []profile.SkillLevel{}},
		{name: "completing a step marks it done and raises the level, keeping years",
			ops: func(s *store.Store, id int64) error {
				return errors.Join(s.SetSkill(ctx, id, profile.SkillLevel{SkillID: 13, Level: 1, Years: 2}),
					s.SavePath(ctx, id, []roadmap.Step{docker}), s.CompleteStep(ctx, id, 13))
			},
			wantSteps:  []roadmap.Step{step(13, 1, 3, roadmap.StatusDone)},
			wantSkills: []profile.SkillLevel{{SkillID: 13, Level: 3, Years: 2}}},
		{name: "completing a step for a skill not in the profile adds it",
			ops: func(s *store.Store, id int64) error {
				return errors.Join(s.SavePath(ctx, id, []roadmap.Step{postgres}), s.CompleteStep(ctx, id, 14))
			},
			wantSteps:  []roadmap.Step{step(14, 0, 3, roadmap.StatusDone)},
			wantSkills: []profile.SkillLevel{{SkillID: 14, Level: 3}}},
		{name: "completing never lowers a higher level",
			ops: func(s *store.Store, id int64) error {
				return errors.Join(s.SavePath(ctx, id, []roadmap.Step{docker}),
					s.SetSkill(ctx, id, profile.SkillLevel{SkillID: 13, Level: 5}), s.CompleteStep(ctx, id, 13))
			},
			wantSteps:  []roadmap.Step{step(13, 1, 3, roadmap.StatusDone)},
			wantSkills: []profile.SkillLevel{{SkillID: 13, Level: 5}}},
		{name: "completing a done step again changes nothing",
			ops: func(s *store.Store, id int64) error {
				return errors.Join(s.SavePath(ctx, id, []roadmap.Step{docker}), s.CompleteStep(ctx, id, 13),
					s.SetSkill(ctx, id, profile.SkillLevel{SkillID: 13, Level: 2}), s.CompleteStep(ctx, id, 13))
			},
			wantSteps:  []roadmap.Step{step(13, 1, 3, roadmap.StatusDone)},
			wantSkills: []profile.SkillLevel{{SkillID: 13, Level: 2}}},
		{name: "completing a missing step",
			ops:     func(s *store.Store, id int64) error { return s.CompleteStep(ctx, id, 13) },
			wantErr: store.ErrNotFound},
		{name: "completing an obsolete step",
			ops: func(s *store.Store, id int64) error {
				return errors.Join(s.SavePath(ctx, id, []roadmap.Step{step(13, 0, 3, roadmap.StatusObsolete)}),
					s.CompleteStep(ctx, id, 13))
			},
			wantErr: store.ErrStepObsolete},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := openMemory(t)
			id, err := s.CreateUser(ctx, "Ada")
			if err != nil {
				t.Fatalf("CreateUser: %v", err)
			}
			err = tt.ops(s, id)
			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("error = %v, want %v", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("ops: %v", err)
			}
			steps, err := s.Path(ctx, id)
			if err != nil {
				t.Fatalf("Path: %v", err)
			}
			if !reflect.DeepEqual(steps, tt.wantSteps) {
				t.Errorf("steps = %+v\nwant    %+v", steps, tt.wantSteps)
			}
			p, err := s.Profile(ctx, id)
			if err != nil {
				t.Fatalf("Profile: %v", err)
			}
			if !reflect.DeepEqual(p.Skills, tt.wantSkills) {
				t.Errorf("skills = %+v, want %+v", p.Skills, tt.wantSkills)
			}
		})
	}
}

func TestMissingUser(t *testing.T) {
	ctx := context.Background()
	s := openMemory(t)
	calls := []struct {
		name string
		call func() error
	}{
		{"Profile", func() error { _, err := s.Profile(ctx, 42); return err }},
		{"SetSkill", func() error { return s.SetSkill(ctx, 42, profile.SkillLevel{SkillID: 52, Level: 1}) }},
		{"DeleteSkill", func() error { return s.DeleteSkill(ctx, 42, 52) }},
		{"SetGoal", func() error { return s.SetGoal(ctx, 42, profile.Goal{Kind: profile.GoalStack, SkillID: 52}) }},
		{"SetOverride", func() error { return s.SetOverride(ctx, 42, profile.Override{SkillID: 13, Level: 3}) }},
		{"DeleteOverride", func() error { return s.DeleteOverride(ctx, 42, 13) }},
		{"Path", func() error { _, err := s.Path(ctx, 42); return err }},
		{"SavePath", func() error { return s.SavePath(ctx, 42, nil) }},
		{"CompleteStep", func() error { return s.CompleteStep(ctx, 42, 13) }},
		{"SetPicks", func() error { return s.SetPicks(ctx, 42, nil) }},
		{"SetCoaching", func() error {
			return s.SetCoaching(ctx, 42, store.Coaching{SkillID: 52, Target: 3, Analogy: "a", Pitfalls: [2]string{"b", "c"}, Exercise: "d", Source: "llm"})
		}},
		{"Coaching", func() error { _, err := s.Coaching(ctx, 42); return err }},
	}
	for _, c := range calls {
		t.Run(c.name, func(t *testing.T) {
			if err := c.call(); !errors.Is(err, store.ErrNotFound) {
				t.Errorf("error = %v, want ErrNotFound", err)
			}
		})
	}
}

// Each case starts from a fresh store with one user and applies its own
// writes, then reads the coaching back.
func TestCoaching(t *testing.T) {
	ctx := context.Background()
	goC := store.Coaching{SkillID: 52, Target: 4, Analogy: "Like Python.", Pitfalls: [2]string{"Errors.", "Classes."}, Exercise: "A CLI.", Source: "llm"}
	dockerC := store.Coaching{SkillID: 13, Target: 3, Analogy: "Like a venv.", Pitfalls: [2]string{"Root.", "Size."}, Exercise: "A Dockerfile.", Source: "fallback"}
	goAgain := goC
	goAgain.Target, goAgain.Analogy, goAgain.Source = 5, "Like Python, but compiled.", "fallback"

	tests := []struct {
		name    string
		writes  []store.Coaching
		want    []store.Coaching
		wantErr bool
	}{
		{name: "none yet", want: []store.Coaching{}},
		{name: "two steps, sorted by skill id", writes: []store.Coaching{goC, dockerC}, want: []store.Coaching{dockerC, goC}},
		{name: "coaching a step again replaces it", writes: []store.Coaching{goC, goAgain}, want: []store.Coaching{goAgain}},
		{name: "an unknown source is rejected", writes: []store.Coaching{{SkillID: 52, Target: 3, Source: "guess"}}, wantErr: true},
		{name: "a target outside 1-5 is rejected", writes: []store.Coaching{{SkillID: 52, Target: 0, Source: "llm"}}, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := openMemory(t)
			id, err := s.CreateUser(ctx, "Ada")
			if err != nil {
				t.Fatalf("CreateUser: %v", err)
			}
			for _, c := range tt.writes {
				err = s.SetCoaching(ctx, id, c)
				if err != nil && !tt.wantErr {
					t.Fatalf("SetCoaching(%+v): %v", c, err)
				}
			}
			if tt.wantErr {
				if err == nil {
					t.Fatal("SetCoaching: want a CHECK constraint error")
				}
				return
			}
			got, err := s.Coaching(ctx, id)
			if err != nil {
				t.Fatalf("Coaching: %v", err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Coaching = %+v\nwant       %+v", got, tt.want)
			}
		})
	}
}

func TestSchemaRejectsBadValues(t *testing.T) {
	ctx := context.Background()
	s := openMemory(t)
	id, err := s.CreateUser(ctx, "Ada")
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	if err := s.SetSkill(ctx, id, profile.SkillLevel{SkillID: 52, Level: 6}); err == nil {
		t.Error("SetSkill with level 6: want a CHECK constraint error")
	}
	if err := s.SetGoal(ctx, id, profile.Goal{Kind: "career"}); err == nil {
		t.Error("SetGoal with kind career: want a CHECK constraint error")
	}
	if err := s.SetOverride(ctx, id, profile.Override{SkillID: 13}); err == nil {
		t.Error("SetOverride adding at level 0: want a CHECK constraint error")
	}
	if err := s.SetOverride(ctx, id, profile.Override{SkillID: 13, Remove: true, Level: 3}); err == nil {
		t.Error("SetOverride removing with a level: want a CHECK constraint error")
	}
}

func TestListUsers(t *testing.T) {
	ctx := context.Background()
	tests := []struct {
		name  string
		names []string
		want  []store.User
	}{
		{"no users", nil, []store.User{}},
		{"sorted by id", []string{"Ada", "Bob"}, []store.User{{ID: 1, Name: "Ada"}, {ID: 2, Name: "Bob"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := openMemory(t)
			for _, n := range tt.names {
				if _, err := s.CreateUser(ctx, n); err != nil {
					t.Fatalf("CreateUser: %v", err)
				}
			}
			got, err := s.ListUsers(ctx)
			if err != nil {
				t.Fatalf("ListUsers: %v", err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("ListUsers = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestMemoryStoresAreSeparate(t *testing.T) {
	ctx := context.Background()
	a, b := openMemory(t), openMemory(t)
	id, err := a.CreateUser(ctx, "Ada")
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	if _, err := b.Profile(ctx, id); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("second store sees the first store's user: %v", err)
	}
}

func TestFileSurvivesReopen(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "test.db")

	s, err := store.Open(ctx, path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	id, err := s.CreateUser(ctx, "Ada")
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	if err := s.SetSkill(ctx, id, profile.SkillLevel{SkillID: 75, Level: 4, Years: 8}); err != nil {
		t.Fatalf("SetSkill: %v", err)
	}
	if err := s.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	// The connection options after "?" must be read by the driver, not
	// become part of the file name.
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("database file not at %s: %v", path, err)
	}

	s, err = store.Open(ctx, path)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	defer s.Close()
	p, err := s.Profile(ctx, id)
	if err != nil {
		t.Fatalf("Profile after reopen: %v", err)
	}
	if p.Name != "Ada" || len(p.Skills) != 1 || p.Skills[0].Years != 8 {
		t.Errorf("after reopen: %+v", p)
	}
}
