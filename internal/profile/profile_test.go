package profile_test

import (
	"strings"
	"testing"

	"github.com/infodatasciencelab/learnpath-go/internal/profile"
	"github.com/infodatasciencelab/learnpath-go/internal/roles"
	"github.com/infodatasciencelab/learnpath-go/internal/skills"
)

func fixtures(t *testing.T) (*skills.Graph, []roles.Role) {
	t.Helper()
	g, err := skills.Parse([]byte(`[
  {"id": 52, "name": "Golang", "parent_id": null},
  {"id": 75, "name": "Python", "parent_id": null}
]`))
	if err != nil {
		t.Fatalf("skills.Parse: %v", err)
	}
	rs, err := roles.Parse([]byte(`[{"id": "backend-go", "name": "Backend Go", "skills": [{"skill_id": 52, "min_level": 4}]}]`), g)
	if err != nil {
		t.Fatalf("roles.Parse: %v", err)
	}
	return g, rs
}

func TestCleanName(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    string
		wantErr string
	}{
		{"trimmed", "  Ada ", "Ada", ""},
		{"empty", "   ", "", "empty"},
		{"at limit", strings.Repeat("é", profile.MaxNameLen), strings.Repeat("é", profile.MaxNameLen), ""},
		{"too long", strings.Repeat("a", profile.MaxNameLen+1), "", "longer than"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := profile.CleanName(tt.input)
			if !errMatches(err, tt.wantErr) || got != tt.want {
				t.Errorf("CleanName(%q) = %q, %v; want %q, error %q", tt.input, got, err, tt.want, tt.wantErr)
			}
		})
	}
}

func TestCheckLevel(t *testing.T) {
	tests := []struct {
		name         string
		level, years int
		wantErr      string
	}{
		{"lowest", 1, 0, ""},
		{"highest", 5, profile.MaxYears, ""},
		{"level 0", 0, 0, "level 0"},
		{"level 6", 6, 0, "level 6"},
		{"negative years", 3, -1, "years -1"},
		{"too many years", 3, profile.MaxYears + 1, "years"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := profile.CheckLevel(tt.level, tt.years); !errMatches(err, tt.wantErr) {
				t.Errorf("CheckLevel(%d, %d) = %v, want error %q", tt.level, tt.years, err, tt.wantErr)
			}
		})
	}
}

func TestGoalClean(t *testing.T) {
	g, rs := fixtures(t)
	tests := []struct {
		name    string
		goal    profile.Goal
		want    profile.Goal
		wantErr string
	}{
		{"role", profile.Goal{Kind: profile.GoalRole, RoleID: "backend-go", Project: "ignored"},
			profile.Goal{Kind: profile.GoalRole, RoleID: "backend-go"}, ""},
		{"unknown role", profile.Goal{Kind: profile.GoalRole, RoleID: "nope"}, profile.Goal{}, `role "nope" does not exist`},
		{"project trimmed", profile.Goal{Kind: profile.GoalProject, Project: "  a chat server ", SkillID: 52},
			profile.Goal{Kind: profile.GoalProject, Project: "a chat server"}, ""},
		{"empty project", profile.Goal{Kind: profile.GoalProject, Project: " "}, profile.Goal{}, "project is empty"},
		{"project too long", profile.Goal{Kind: profile.GoalProject, Project: strings.Repeat("x", profile.MaxProjectLen+1)},
			profile.Goal{}, "longer than"},
		{"stack", profile.Goal{Kind: profile.GoalStack, SkillID: 52, RoleID: "backend-go"},
			profile.Goal{Kind: profile.GoalStack, SkillID: 52}, ""},
		{"unknown stack skill", profile.Goal{Kind: profile.GoalStack, SkillID: 999}, profile.Goal{}, "skill 999 does not exist"},
		{"unknown kind", profile.Goal{Kind: "career"}, profile.Goal{}, "not one of"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := tt.goal.Clean(g, rs)
			if !errMatches(err, tt.wantErr) || got != tt.want {
				t.Errorf("Clean() = %+v, %v; want %+v, error %q", got, err, tt.want, tt.wantErr)
			}
		})
	}
}

func TestCheckOverride(t *testing.T) {
	tests := []struct {
		name    string
		o       profile.Override
		wantErr string
	}{
		{"add at level 3", profile.Override{SkillID: 13, Level: 3}, ""},
		{"add without level", profile.Override{SkillID: 13}, "level 0"},
		{"add at level 6", profile.Override{SkillID: 13, Level: 6}, "level 6"},
		{"remove", profile.Override{SkillID: 13, Remove: true}, ""},
		{"remove with level", profile.Override{SkillID: 13, Remove: true, Level: 2}, "a removal has no level"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := profile.CheckOverride(tt.o); !errMatches(err, tt.wantErr) {
				t.Errorf("CheckOverride(%+v) = %v, want error %q", tt.o, err, tt.wantErr)
			}
		})
	}
}

func TestProfileLevel(t *testing.T) {
	p := profile.Profile{Skills: []profile.SkillLevel{{SkillID: 75, Level: 4}}}
	if got := p.Level(75); got != 4 {
		t.Errorf("Level(75) = %d, want 4", got)
	}
	if got := p.Level(52); got != 0 {
		t.Errorf("Level(52) = %d, want 0", got)
	}
}

// errMatches reports whether err is nil when want is "", or contains want.
func errMatches(err error, want string) bool {
	if want == "" {
		return err == nil
	}
	return err != nil && strings.Contains(err.Error(), want)
}
