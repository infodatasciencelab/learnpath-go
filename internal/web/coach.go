package web

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/infodatasciencelab/learnpath-go/internal/coach"
	"github.com/infodatasciencelab/learnpath-go/internal/profile"
	"github.com/infodatasciencelab/learnpath-go/internal/roadmap"
	"github.com/infodatasciencelab/learnpath-go/internal/roles"
	"github.com/infodatasciencelab/learnpath-go/internal/store"
)

// coachTimeout bounds one coaching run, all model calls included.
const coachTimeout = 45 * time.Second

var errStepNotTodo = errors.New("only a todo step can be coached")

type coachingJSON struct {
	SkillID  int       `json:"skill_id"`
	Name     string    `json:"name"`
	Target   int       `json:"target"`
	Analogy  string    `json:"analogy"`
	Pitfalls [2]string `json:"pitfalls"`
	Exercise string    `json:"first_exercise"`
	Source   string    `json:"source"`
	Note     string    `json:"note,omitempty"`
}

// coachStep writes coaching for a todo step and stores it. POST may call the
// model; GET only shows what is stored.
func (s *Server) coachStep(w http.ResponseWriter, r *http.Request) {
	id, ok := s.userID(w, r)
	if !ok {
		return
	}
	skillID, ok := s.skillID(w, r)
	if !ok {
		return
	}
	v, err := s.runCoach(r.Context(), id, skillID)
	if !s.storeOK(w, err) {
		return
	}
	s.writeJSON(w, http.StatusOK, v)
}

func (s *Server) coachStepForm(w http.ResponseWriter, r *http.Request) {
	id, ok := s.pathInt(w, r, "id")
	if !ok {
		return
	}
	skillID, ok := s.pathInt(w, r, "skillID")
	if !ok {
		return
	}
	if _, err := s.runCoach(r.Context(), id, int(skillID)); s.storeFailed(w, err) {
		return
	}
	redirect(w, r, "/users/%d/path#step-%d", id, skillID)
}

func (s *Server) runCoach(ctx context.Context, id int64, skillID int) (coachingJSON, error) {
	p, err := s.profiles.Profile(ctx, id)
	if err != nil {
		return coachingJSON{}, err
	}
	steps, err := s.profiles.Path(ctx, id)
	if err != nil {
		return coachingJSON{}, err
	}
	i := slices.IndexFunc(steps, func(st roadmap.Step) bool { return st.SkillID == skillID })
	if i < 0 {
		return coachingJSON{}, fmt.Errorf("step for skill %d: %w", skillID, store.ErrNotFound)
	}
	st := steps[i]
	if st.Status != roadmap.StatusTodo {
		return coachingJSON{}, fmt.Errorf("skill %d is %s: %w", skillID, st.Status, errStepNotTodo)
	}

	ctx, cancel := context.WithTimeout(ctx, coachTimeout)
	defer cancel()
	start := time.Now()
	res := s.coacher.Advise(ctx, s.coachInput(p, st))
	s.logger.Info("coach run", "user", id, "skill", skillID, "source", res.Source,
		"turns", res.Turns, "elapsed", time.Since(start).Round(time.Millisecond), "note", res.Note)

	c := store.Coaching{SkillID: skillID, Target: st.Target, Analogy: res.Advice.Analogy,
		Pitfalls: res.Advice.Pitfalls, Exercise: res.Advice.Exercise, Source: res.Source}
	if err := s.profiles.SetCoaching(ctx, id, c); err != nil {
		return coachingJSON{}, err
	}
	v := s.toCoachingJSON(c)
	v.Note = res.Note
	return v, nil
}

// coachInput describes the step, the goal and the user's strongest skill:
// the highest level, then the most years, then the lowest id, leaving out
// the step's own skill.
func (s *Server) coachInput(p profile.Profile, st roadmap.Step) coach.Input {
	sk, _ := s.graph.Skill(st.SkillID)
	in := coach.Input{Skill: sk.Name, From: st.From, Target: st.Target, Goal: s.goalText(p.Goal)}
	if parent, ok := s.graph.Skill(sk.ParentID); ok {
		in.Parent = parent.Name
	}
	var best *profile.SkillLevel
	for i, sl := range p.Skills {
		if sl.SkillID == st.SkillID {
			continue
		}
		if best == nil || cmp.Or(cmp.Compare(sl.Level, best.Level), cmp.Compare(sl.Years, best.Years), cmp.Compare(best.SkillID, sl.SkillID)) > 0 {
			best = &p.Skills[i]
		}
	}
	if best != nil {
		bs, _ := s.graph.Skill(best.SkillID)
		in.Strongest = coach.Strength{Name: bs.Name, Level: best.Level, Years: best.Years}
	}
	return in
}

func (s *Server) goalText(g *profile.Goal) string {
	if g == nil {
		return "none set"
	}
	switch g.Kind {
	case profile.GoalRole:
		if r, ok := roles.Find(s.roles, g.RoleID); ok {
			return "the role " + r.Name
		}
	case profile.GoalStack:
		if sk, ok := s.graph.Skill(g.SkillID); ok {
			return "working knowledge of " + sk.Name
		}
	case profile.GoalProject:
		return "a project: " + g.Project
	}
	return string(g.Kind)
}

func (s *Server) toCoachingJSON(c store.Coaching) coachingJSON {
	sk, _ := s.graph.Skill(c.SkillID)
	return coachingJSON{SkillID: c.SkillID, Name: sk.Name, Target: c.Target, Analogy: c.Analogy,
		Pitfalls: c.Pitfalls, Exercise: c.Exercise, Source: c.Source}
}
