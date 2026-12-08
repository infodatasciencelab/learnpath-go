package web

import (
	"context"
	"net/http"

	"github.com/infodatasciencelab/learnpath-go/internal/roadmap"
	"github.com/infodatasciencelab/learnpath-go/internal/skills"
	"github.com/infodatasciencelab/learnpath-go/internal/store"
)

type stepJSON struct {
	SkillID    int    `json:"skill_id"`
	Name       string `json:"name"`
	From       int    `json:"from"`
	FromName   string `json:"from_name"`
	Target     int    `json:"target"`
	TargetName string `json:"target_name"`
	Reason     string `json:"reason"`
	Status     string `json:"status"`
	// Coaching is shown only if it was written for the step's current target.
	Coaching *coachingJSON `json:"coaching,omitempty"`
}

type skillRefJSON struct {
	SkillID int    `json:"skill_id"`
	Name    string `json:"name"`
}

type changesJSON struct {
	Added            []skillRefJSON `json:"added"`
	Obsoleted        []skillRefJSON `json:"obsoleted"`
	Kept             []skillRefJSON `json:"kept"`
	KeptDone         []skillRefJSON `json:"kept_done"`
	DoneStillMissing []skillRefJSON `json:"done_still_missing"`
}

type pathJSON struct {
	UserID  int64        `json:"user_id"`
	Goal    *goalJSON    `json:"goal"`
	Notice  string       `json:"notice,omitempty"`
	Steps   []stepJSON   `json:"steps"`
	Next    *stepJSON    `json:"next"`
	Todo    int          `json:"todo"`
	Done    int          `json:"done"`
	Changes *changesJSON `json:"changes,omitempty"`
}

// getPath shows the saved path; it never rebuilds it (GET never writes).
func (s *Server) getPath(w http.ResponseWriter, r *http.Request) {
	id, ok := s.userID(w, r)
	if !ok {
		return
	}
	v, err := s.pathView(r.Context(), id)
	if !s.storeOK(w, err) {
		return
	}
	s.writeJSON(w, http.StatusOK, v)
}

// postPath rebuilds the path from the current gap with the merge rule and
// returns it with a summary of the changes.
func (s *Server) postPath(w http.ResponseWriter, r *http.Request) {
	id, ok := s.userID(w, r)
	if !ok {
		return
	}
	v, err := s.rebuildPath(r.Context(), id)
	if !s.storeOK(w, err) {
		return
	}
	s.writeJSON(w, http.StatusOK, v)
}

func (s *Server) completeStep(w http.ResponseWriter, r *http.Request) {
	id, ok := s.userID(w, r)
	if !ok {
		return
	}
	skillID, ok := s.skillID(w, r)
	if !ok {
		return
	}
	if !s.storeOK(w, s.profiles.CompleteStep(r.Context(), id, skillID)) {
		return
	}
	v, err := s.pathView(r.Context(), id)
	if !s.storeOK(w, err) {
		return
	}
	s.writeJSON(w, http.StatusOK, v)
}

// rebuildPath merges the current gap into the saved path, saves it and
// returns the new path with a summary of the changes.
func (s *Server) rebuildPath(ctx context.Context, id int64) (pathJSON, error) {
	p, err := s.profiles.Profile(ctx, id)
	if err != nil {
		return pathJSON{}, err
	}
	res, notice, err := s.computeGap(p)
	if err != nil {
		return pathJSON{}, err
	}
	old, err := s.profiles.Path(ctx, id)
	if err != nil {
		return pathJSON{}, err
	}
	steps, ch := roadmap.Merge(old, res.Missing)
	if err := s.profiles.SavePath(ctx, id, steps); err != nil {
		return pathJSON{}, err
	}
	v, err := s.pathView(ctx, id)
	if err != nil {
		return pathJSON{}, err
	}
	v.Notice = notice
	v.Changes = s.toChangesJSON(ch)
	return v, nil
}

// pathView loads the saved path in path order, with the next step and counts.
func (s *Server) pathView(ctx context.Context, id int64) (pathJSON, error) {
	p, err := s.profiles.Profile(ctx, id)
	if err != nil {
		return pathJSON{}, err
	}
	steps, err := s.profiles.Path(ctx, id)
	if err != nil {
		return pathJSON{}, err
	}
	coaching, err := s.profiles.Coaching(ctx, id)
	if err != nil {
		return pathJSON{}, err
	}
	bySkill := make(map[int]store.Coaching, len(coaching))
	for _, c := range coaching {
		bySkill[c.SkillID] = c
	}
	ordered := roadmap.Order(s.graph, steps)
	out := pathJSON{UserID: id, Goal: toProfileJSON(p, s.graph, s.roles).Goal, Steps: make([]stepJSON, 0, len(ordered))}
	for _, st := range ordered {
		sj := s.toStepJSON(st)
		if c, ok := bySkill[st.SkillID]; ok && c.Target == st.Target {
			cj := s.toCoachingJSON(c)
			sj.Coaching = &cj
		}
		out.Steps = append(out.Steps, sj)
		switch st.Status {
		case roadmap.StatusTodo:
			out.Todo++
		case roadmap.StatusDone:
			out.Done++
		}
	}
	if next, ok := roadmap.Next(ordered); ok {
		nj := s.toStepJSON(next)
		out.Next = &nj
	}
	return out, nil
}

func (s *Server) toStepJSON(st roadmap.Step) stepJSON {
	sk, _ := s.graph.Skill(st.SkillID)
	return stepJSON{
		SkillID: st.SkillID, Name: sk.Name,
		From: st.From, FromName: currentName(st.From),
		Target: st.Target, TargetName: skills.LevelName(st.Target),
		Reason: string(st.Reason), Status: string(st.Status),
	}
}

func (s *Server) toChangesJSON(ch roadmap.Changes) *changesJSON {
	refs := func(ids []int) []skillRefJSON {
		out := make([]skillRefJSON, 0, len(ids))
		for _, id := range ids {
			sk, _ := s.graph.Skill(id)
			out = append(out, skillRefJSON{SkillID: id, Name: sk.Name})
		}
		return out
	}
	return &changesJSON{
		Added: refs(ch.Added), Obsoleted: refs(ch.Obsoleted), Kept: refs(ch.Kept),
		KeptDone: refs(ch.KeptDone), DoneStillMissing: refs(ch.DoneStillMissing),
	}
}
