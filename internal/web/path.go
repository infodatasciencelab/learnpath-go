package web

import (
	"errors"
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
	s.writePath(w, r, id, nil, "")
}

// postPath rebuilds the path from the current gap with the merge rule and
// returns it with a summary of the changes.
func (s *Server) postPath(w http.ResponseWriter, r *http.Request) {
	id, ok := s.userID(w, r)
	if !ok {
		return
	}
	ch, notice, ok := s.rebuildPath(w, r, id)
	if !ok {
		return
	}
	s.writePath(w, r, id, &ch, notice)
}

// rebuildPath merges the current gap into the saved path and saves it. It
// writes the error response itself and reports whether it succeeded.
func (s *Server) rebuildPath(w http.ResponseWriter, r *http.Request, id int64) (roadmap.Changes, string, bool) {
	p, err := s.profiles.Profile(r.Context(), id)
	if !s.storeOK(w, err) {
		return roadmap.Changes{}, "", false
	}
	res, notice, err := s.computeGap(p)
	if err != nil {
		s.serverError(w, err)
		return roadmap.Changes{}, "", false
	}
	old, err := s.profiles.Path(r.Context(), id)
	if !s.storeOK(w, err) {
		return roadmap.Changes{}, "", false
	}
	steps, ch := roadmap.Merge(old, res.Missing)
	if !s.storeOK(w, s.profiles.SavePath(r.Context(), id, steps)) {
		return roadmap.Changes{}, "", false
	}
	return ch, notice, true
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
	err := s.profiles.CompleteStep(r.Context(), id, skillID)
	if errors.Is(err, store.ErrStepObsolete) {
		s.writeError(w, http.StatusConflict, err)
		return
	}
	if !s.storeOK(w, err) {
		return
	}
	s.writePath(w, r, id, nil, "")
}

func (s *Server) writePath(w http.ResponseWriter, r *http.Request, id int64, ch *roadmap.Changes, notice string) {
	out, ok := s.pathView(w, r, id)
	if !ok {
		return
	}
	out.Notice = notice
	if ch != nil {
		out.Changes = s.toChangesJSON(*ch)
	}
	s.writeJSON(w, http.StatusOK, out)
}

// pathView loads the path in path order, with the next step and counts.
func (s *Server) pathView(w http.ResponseWriter, r *http.Request, id int64) (pathJSON, bool) {
	p, err := s.profiles.Profile(r.Context(), id)
	if !s.storeOK(w, err) {
		return pathJSON{}, false
	}
	steps, err := s.profiles.Path(r.Context(), id)
	if !s.storeOK(w, err) {
		return pathJSON{}, false
	}
	ordered := roadmap.Order(s.graph, steps)
	out := pathJSON{UserID: id, Goal: toProfileJSON(p, s.graph, s.roles).Goal, Steps: make([]stepJSON, 0, len(ordered))}
	for _, st := range ordered {
		out.Steps = append(out.Steps, s.toStepJSON(st))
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
	return out, true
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
