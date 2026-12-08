package web

import (
	"context"
	"net/http"

	"github.com/infodatasciencelab/learnpath-go/internal/profile"
	"github.com/infodatasciencelab/learnpath-go/internal/roadmap"
)

// previewJSON is what a goal change would do to the saved path. Nothing is
// saved: Saved is always false, and the model is never called.
type previewJSON struct {
	UserID  int64        `json:"user_id"`
	Goal    *goalJSON    `json:"goal"`
	Notice  string       `json:"notice,omitempty"`
	Changes *changesJSON `json:"changes"`
	Saved   bool         `json:"saved"`
}

const projectPreviewNotice = "a project goal's skills are picked by the agent after the change; " +
	"the preview never calls the model, so it shows only your manual changes"

// previewGoal shows what setting the goal in the body would add to the path,
// make obsolete and keep, without saving anything.
func (s *Server) previewGoal(w http.ResponseWriter, r *http.Request) {
	id, ok := s.userID(w, r)
	if !ok {
		return
	}
	g, ok := s.decodeGoal(w, r)
	if !ok {
		return
	}
	v, err := s.preview(r.Context(), id, g)
	if !s.storeOK(w, err) {
		return
	}
	s.writeJSON(w, http.StatusOK, v)
}

// previewGoalForm renders the path page with the preview above it.
func (s *Server) previewGoalForm(w http.ResponseWriter, r *http.Request) {
	id, ok := s.pathInt(w, r, "id")
	if !ok || !s.parseForm(w, r) {
		return
	}
	g, ok := s.formGoal(w, r)
	if !ok {
		return
	}
	pv, err := s.preview(r.Context(), id, g)
	if s.storeFailed(w, err) {
		return
	}
	v, err := s.pathView(r.Context(), id)
	if s.storeFailed(w, err) {
		return
	}
	data := s.newPage("Learning path", id)
	data.Path, data.Preview = &v, &pv
	s.render(w, http.StatusOK, "path", data)
}

// preview applies the goal to a copy of the profile, as SetGoal would (the
// project picks are cleared; manual gap changes stay), and merges the new gap
// into the saved path in memory only.
func (s *Server) preview(ctx context.Context, id int64, g profile.Goal) (previewJSON, error) {
	p, err := s.profiles.Profile(ctx, id)
	if err != nil {
		return previewJSON{}, err
	}
	p.Goal, p.Picks = &g, nil
	res, notice, err := s.computeGap(p)
	if err != nil {
		return previewJSON{}, err
	}
	if g.Kind == profile.GoalProject {
		notice = projectPreviewNotice
	}
	old, err := s.profiles.Path(ctx, id)
	if err != nil {
		return previewJSON{}, err
	}
	_, ch := roadmap.Merge(old, res.Missing)
	return previewJSON{UserID: id, Goal: toProfileJSON(p, s.graph, s.roles).Goal, Notice: notice, Changes: s.toChangesJSON(ch)}, nil
}
