package store_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/infodatasciencelab/learnpath-go/internal/profile"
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

	tests := []struct {
		name          string
		ops           func(s *store.Store, id int64) error
		wantSkills    []profile.SkillLevel
		wantOverrides []profile.Override // nil means none
		wantGoal      *profile.Goal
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
			want := profile.Profile{ID: id, Name: "Ada", Skills: tt.wantSkills, Overrides: wantOverrides, Goal: tt.wantGoal}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("Profile = %+v (goal %+v)\nwant      %+v (goal %+v)", got, got.Goal, want, want.Goal)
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
	}
	for _, c := range calls {
		t.Run(c.name, func(t *testing.T) {
			if err := c.call(); !errors.Is(err, store.ErrNotFound) {
				t.Errorf("error = %v, want ErrNotFound", err)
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
