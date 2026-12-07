package web

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/infodatasciencelab/learnpath-go/internal/gap"
	"github.com/infodatasciencelab/learnpath-go/internal/profile"
	"github.com/infodatasciencelab/learnpath-go/internal/skills"
)

type gapItemJSON struct {
	SkillID     int    `json:"skill_id"`
	Name        string `json:"name"`
	Current     int    `json:"current"`
	CurrentName string `json:"current_name"`
	Target      int    `json:"target"`
	TargetName  string `json:"target_name"`
	Reason      string `json:"reason"`
}

type manualJSON struct {
	SkillID int    `json:"skill_id"`
	Name    string `json:"name"`
	Action  string `json:"action"`
	Level   int    `json:"level,omitempty"`
}

type gapJSON struct {
	UserID  int64         `json:"user_id"`
	Goal    *goalJSON     `json:"goal"`
	Notice  string        `json:"notice,omitempty"`
	Missing []gapItemJSON `json:"missing"`
	Manual  []manualJSON  `json:"manual"`
}

func (s *Server) getGap(w http.ResponseWriter, r *http.Request) {
	id, ok := s.userID(w, r)
	if !ok {
		return
	}
	s.writeGap(w, r, id)
}

func (s *Server) putManual(w http.ResponseWriter, r *http.Request) {
	id, ok := s.userID(w, r)
	if !ok {
		return
	}
	skillID, ok := s.skillID(w, r)
	if !ok {
		return
	}
	var req struct {
		Action string `json:"action"`
		Level  int    `json:"level"`
	}
	if !s.decode(w, r, &req) {
		return
	}
	o, err := parseOverride(skillID, req.Action, req.Level)
	if err != nil {
		s.writeError(w, http.StatusBadRequest, err)
		return
	}
	if !s.storeOK(w, s.profiles.SetOverride(r.Context(), id, o)) {
		return
	}
	s.writeGap(w, r, id)
}

// parseOverride builds and checks a manual gap change from an action name.
func parseOverride(skillID int, action string, level int) (profile.Override, error) {
	o := profile.Override{SkillID: skillID, Level: level}
	switch action {
	case "add":
	case "remove":
		o.Remove = true
	default:
		return profile.Override{}, fmt.Errorf("action %q is not add or remove", action)
	}
	if err := profile.CheckOverride(o); err != nil {
		return profile.Override{}, err
	}
	return o, nil
}

func (s *Server) deleteManual(w http.ResponseWriter, r *http.Request) {
	id, ok := s.userID(w, r)
	if !ok {
		return
	}
	skillID, ok := s.skillID(w, r)
	if !ok {
		return
	}
	if !s.storeOK(w, s.profiles.DeleteOverride(r.Context(), id, skillID)) {
		return
	}
	s.writeGap(w, r, id)
}

func (s *Server) writeGap(w http.ResponseWriter, r *http.Request, id int64) {
	v, err := s.gapView(r.Context(), id)
	if !s.storeOK(w, err) {
		return
	}
	s.writeJSON(w, http.StatusOK, v)
}

// gapView computes the user's gap in its JSON shape, also used by the pages.
func (s *Server) gapView(ctx context.Context, id int64) (gapJSON, error) {
	p, err := s.profiles.Profile(ctx, id)
	if err != nil {
		return gapJSON{}, err
	}
	res, notice, err := s.computeGap(p)
	if err != nil {
		return gapJSON{}, err
	}
	out := gapJSON{UserID: id, Notice: notice, Goal: toProfileJSON(p, s.graph, s.roles).Goal}
	out.Missing = make([]gapItemJSON, 0, len(res.Missing))
	for _, it := range res.Missing {
		sk, _ := s.graph.Skill(it.SkillID)
		out.Missing = append(out.Missing, gapItemJSON{
			SkillID: it.SkillID, Name: sk.Name,
			Current: it.Current, CurrentName: currentName(it.Current),
			Target: it.Target, TargetName: skills.LevelName(it.Target),
			Reason: string(it.Reason),
		})
	}
	out.Manual = make([]manualJSON, 0, len(res.Manual))
	for _, o := range res.Manual {
		sk, _ := s.graph.Skill(o.SkillID)
		m := manualJSON{SkillID: o.SkillID, Name: sk.Name, Action: "add", Level: o.Level}
		if o.Remove {
			m.Action = "remove"
		}
		out.Manual = append(out.Manual, m)
	}
	return out, nil
}

// computeGap computes a profile's gap. With no goal yet, or a project goal
// whose skills are not picked yet, the gap holds only the manual changes and
// notice says why.
func (s *Server) computeGap(p profile.Profile) (gap.Result, string, error) {
	var notice string
	required, err := gap.Targets(p.Goal, s.roles, p.Picks)
	switch {
	case errors.Is(err, gap.ErrNoGoal), errors.Is(err, gap.ErrProjectNotPicked):
		notice = err.Error()
		required = map[int]int{}
	case err != nil:
		return gap.Result{}, "", err
	}
	return gap.Compute(s.graph, p, required), notice, nil
}

// currentName labels the user's current level; 0 means the skill is not in
// the profile, shown as "none" rather than an empty string.
func currentName(level int) string {
	if level == 0 {
		return "none"
	}
	return skills.LevelName(level)
}
