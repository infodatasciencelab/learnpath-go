package main

import (
	"context"
	"reflect"
	"testing"

	learnpath "github.com/infodatasciencelab/learnpath-go"
	"github.com/infodatasciencelab/learnpath-go/internal/profile"
	"github.com/infodatasciencelab/learnpath-go/internal/store"
	"github.com/infodatasciencelab/learnpath-go/internal/web"
)

// Each case opens a fresh in-memory store, runs its own setup, then seeds.
func TestSeed(t *testing.T) {
	ctx := context.Background()
	d, err := learnpath.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	wantSkills := []profile.SkillLevel{ // sorted by skill id: Docker, Python, SQL, Git
		{SkillID: 13, Level: 2, Years: 2}, {SkillID: 75, Level: 4, Years: 8},
		{SkillID: 92, Level: 3, Years: 5}, {SkillID: 233, Level: 3, Years: 6},
	}
	tests := []struct {
		name      string
		setup     func(st *store.Store) error
		wantID    int64
		wantUsers int
	}{
		{name: "an empty database gets the demo user", setup: func(*store.Store) error { return nil }, wantID: 1, wantUsers: 1},
		{name: "seeding twice adds nothing", setup: func(st *store.Store) error { _, err := seed(ctx, st, d.Graph); return err },
			wantID: 0, wantUsers: 1},
		{name: "a database with users is left alone", setup: func(st *store.Store) error { _, err := st.CreateUser(ctx, "Ada"); return err },
			wantID: 0, wantUsers: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			st, err := store.Open(ctx, ":memory:")
			if err != nil {
				t.Fatalf("Open: %v", err)
			}
			defer st.Close()
			if err := tt.setup(st); err != nil {
				t.Fatalf("setup: %v", err)
			}
			id, err := seed(ctx, st, d.Graph)
			if err != nil || id != tt.wantID {
				t.Fatalf("seed = %d, %v; want %d, nil", id, err, tt.wantID)
			}
			users, err := st.ListUsers(ctx)
			if err != nil || len(users) != tt.wantUsers {
				t.Fatalf("ListUsers = %v, %v; want %d users", users, err, tt.wantUsers)
			}
			if id == 0 {
				return
			}
			p, err := st.Profile(ctx, id)
			if err != nil {
				t.Fatalf("Profile: %v", err)
			}
			if p.Name != demoName || !reflect.DeepEqual(p.Skills, wantSkills) {
				t.Errorf("profile = %q %+v, want %q %+v", p.Name, p.Skills, demoName, wantSkills)
			}
			if p.Goal == nil || p.Goal.Kind != profile.GoalRole || p.Goal.RoleID != "backend-go" {
				t.Errorf("goal = %+v, want role backend-go", p.Goal)
			}
		})
	}
}

func TestResolveMode(t *testing.T) {
	tests := []struct {
		name        string
		env         string
		hasKey      bool
		wantMode    string
		wantWarning bool
		wantErr     bool
	}{
		{name: "unset with a key is live", env: "", hasKey: true, wantMode: "live"},
		{name: "unset without a key is off", env: "", hasKey: false, wantMode: "off"},
		{name: "off with a key stays off", env: "off", hasKey: true, wantMode: "off"},
		{name: "off without a key", env: "off", hasKey: false, wantMode: "off"},
		{name: "fail with a key stays fail", env: "fail", hasKey: true, wantMode: "fail"},
		{name: "fail without a key", env: "fail", hasKey: false, wantMode: "fail"},
		{name: "live with a key", env: "live", hasKey: true, wantMode: "live"},
		{name: "live without a key falls back to off with a warning", env: "live", hasKey: false, wantMode: "off", wantWarning: true},
		{name: "unknown mode is an error", env: "bogus", hasKey: true, wantErr: true},
		{name: "mode is case sensitive", env: "LIVE", hasKey: true, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mode, warning, err := resolveMode(tt.env, tt.hasKey)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("resolveMode(%q, %v) = %q, nil; want an error", tt.env, tt.hasKey, mode)
				}
				return
			}
			if err != nil {
				t.Fatalf("resolveMode(%q, %v): %v", tt.env, tt.hasKey, err)
			}
			if mode != tt.wantMode {
				t.Errorf("mode = %q, want %q", mode, tt.wantMode)
			}
			if (warning != "") != tt.wantWarning {
				t.Errorf("warning = %q, want a warning: %v", warning, tt.wantWarning)
			}
		})
	}
}

// Each case resolves the mode first, as main does, then maps it to the badge.
func TestAIMode(t *testing.T) {
	tests := []struct {
		name   string
		env    string
		hasKey bool
		want   web.AIMode
	}{
		{name: "unset with a key is live", env: "", hasKey: true, want: web.AILive},
		{name: "unset without a key is off for lack of a key", env: "", hasKey: false, want: web.AIOffNoKey},
		{name: "live without a key is off for lack of a key", env: "live", hasKey: false, want: web.AIOffNoKey},
		{name: "live with a key is live", env: "live", hasKey: true, want: web.AILive},
		{name: "off with a key is a choice", env: "off", hasKey: true, want: web.AIOff},
		{name: "off without a key is still a choice", env: "off", hasKey: false, want: web.AIOff},
		{name: "fail with a key", env: "fail", hasKey: true, want: web.AIFail},
		{name: "fail without a key", env: "fail", hasKey: false, want: web.AIFail},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mode, _, err := resolveMode(tt.env, tt.hasKey)
			if err != nil {
				t.Fatalf("resolveMode: %v", err)
			}
			if got := aiMode(tt.env, mode, tt.hasKey); got != tt.want {
				t.Errorf("aiMode = %q, want %q", got, tt.want)
			}
		})
	}
}
