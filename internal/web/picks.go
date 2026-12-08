package web

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/infodatasciencelab/learnpath-go/internal/profile"
	"github.com/infodatasciencelab/learnpath-go/internal/skills"
)

// pickTimeout bounds one agent run, all model calls included.
const pickTimeout = 90 * time.Second

var errNotProject = errors.New("the goal is not a project; set a project goal first")

type pickJSON struct {
	SkillID   int    `json:"skill_id"`
	Name      string `json:"name"`
	Level     int    `json:"level"`
	LevelName string `json:"level_name"`
	Reason    string `json:"reason"`
	Source    string `json:"source"`
}

type pickResultJSON struct {
	UserID int64      `json:"user_id"`
	Source string     `json:"source"`
	Note   string     `json:"note,omitempty"`
	Skills []pickJSON `json:"skills"`
}

// pickSkills runs the agent on the user's project goal and saves the picks.
// POST may call the model; GET never does.
func (s *Server) pickSkills(w http.ResponseWriter, r *http.Request) {
	id, ok := s.userID(w, r)
	if !ok {
		return
	}
	res, err := s.runPick(r.Context(), id)
	if errors.Is(err, errNotProject) {
		s.writeError(w, http.StatusConflict, err)
		return
	}
	if !s.storeOK(w, err) {
		return
	}
	s.writeJSON(w, http.StatusOK, res)
}

func (s *Server) pickSkillsForm(w http.ResponseWriter, r *http.Request) {
	id, ok := s.pathInt(w, r, "id")
	if !ok {
		return
	}
	_, err := s.runPick(r.Context(), id)
	if errors.Is(err, errNotProject) {
		s.pageError(w, http.StatusConflict, err)
		return
	}
	if s.storeFailed(w, err) {
		return
	}
	redirect(w, r, "/users/%d", id)
}

func (s *Server) runPick(ctx context.Context, id int64) (pickResultJSON, error) {
	p, err := s.profiles.Profile(ctx, id)
	if err != nil {
		return pickResultJSON{}, err
	}
	if p.Goal == nil || p.Goal.Kind != profile.GoalProject {
		return pickResultJSON{}, errNotProject
	}
	ctx, cancel := context.WithTimeout(ctx, pickTimeout)
	defer cancel()
	start := time.Now()
	res := s.picker.Pick(ctx, p.Goal.Project)
	s.logger.Info("agent run", "user", id, "source", res.Source, "picks", len(res.Picks),
		"turns", res.Turns, "elapsed", time.Since(start).Round(time.Millisecond), "note", res.Note)

	picks := make([]profile.GoalSkill, 0, len(res.Picks))
	for _, pk := range res.Picks {
		picks = append(picks, profile.GoalSkill{SkillID: pk.SkillID, Level: pk.Level, Reason: pk.Reason, Source: res.Source})
	}
	if err := s.profiles.SetPicks(ctx, id, picks); err != nil {
		return pickResultJSON{}, err
	}
	return pickResultJSON{UserID: id, Source: res.Source, Note: res.Note, Skills: toPicksJSON(s.graph, picks)}, nil
}

func toPicksJSON(g *skills.Graph, picks []profile.GoalSkill) []pickJSON {
	out := make([]pickJSON, 0, len(picks))
	for _, p := range picks {
		sk, _ := g.Skill(p.SkillID)
		out = append(out, pickJSON{SkillID: p.SkillID, Name: sk.Name, Level: p.Level,
			LevelName: skills.LevelName(p.Level), Reason: p.Reason, Source: p.Source})
	}
	return out
}
