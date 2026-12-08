package web

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"

	"github.com/infodatasciencelab/learnpath-go/internal/profile"
	"github.com/infodatasciencelab/learnpath-go/internal/roles"
	"github.com/infodatasciencelab/learnpath-go/internal/skills"
	"github.com/infodatasciencelab/learnpath-go/internal/store"
)

const maxBodyBytes = 64 << 10

// JSON shapes of the API. Names and level labels are added for readability.
type skillJSON struct {
	SkillID   int    `json:"skill_id"`
	Name      string `json:"name"`
	Level     int    `json:"level"`
	LevelName string `json:"level_name"`
	Years     int    `json:"years"`
}

type goalJSON struct {
	Kind      string `json:"kind"`
	RoleID    string `json:"role_id,omitempty"`
	RoleName  string `json:"role_name,omitempty"`
	Project   string `json:"project,omitempty"`
	SkillID   int    `json:"skill_id,omitempty"`
	SkillName string `json:"skill_name,omitempty"`
	// Picks are the skills picked for a project goal, once picked.
	Picks []pickJSON `json:"picks,omitempty"`
}

type profileJSON struct {
	ID     int64       `json:"id"`
	Name   string      `json:"name"`
	Skills []skillJSON `json:"skills"`
	Goal   *goalJSON   `json:"goal"`
}

type errorJSON struct {
	Error string `json:"error"`
}

func (s *Server) createUser(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name string `json:"name"`
	}
	if !s.decode(w, r, &req) {
		return
	}
	name, err := profile.CleanName(req.Name)
	if err != nil {
		s.writeError(w, http.StatusBadRequest, err)
		return
	}
	id, err := s.profiles.CreateUser(r.Context(), name)
	if err != nil {
		s.serverError(w, err)
		return
	}
	w.Header().Set("Location", fmt.Sprintf("/api/users/%d", id))
	s.writeProfile(w, r, id, http.StatusCreated)
}

func (s *Server) getUser(w http.ResponseWriter, r *http.Request) {
	id, ok := s.userID(w, r)
	if !ok {
		return
	}
	s.writeProfile(w, r, id, http.StatusOK)
}

func (s *Server) putSkill(w http.ResponseWriter, r *http.Request) {
	id, ok := s.userID(w, r)
	if !ok {
		return
	}
	skillID, ok := s.skillID(w, r)
	if !ok {
		return
	}
	var req struct {
		Level int `json:"level"`
		Years int `json:"years"`
	}
	if !s.decode(w, r, &req) {
		return
	}
	if err := profile.CheckLevel(req.Level, req.Years); err != nil {
		s.writeError(w, http.StatusBadRequest, err)
		return
	}
	err := s.profiles.SetSkill(r.Context(), id, profile.SkillLevel{SkillID: skillID, Level: req.Level, Years: req.Years})
	if !s.storeOK(w, err) {
		return
	}
	s.writeProfile(w, r, id, http.StatusOK)
}

func (s *Server) deleteSkill(w http.ResponseWriter, r *http.Request) {
	id, ok := s.userID(w, r)
	if !ok {
		return
	}
	skillID, ok := s.skillID(w, r)
	if !ok {
		return
	}
	if !s.storeOK(w, s.profiles.DeleteSkill(r.Context(), id, skillID)) {
		return
	}
	s.writeProfile(w, r, id, http.StatusOK)
}

func (s *Server) putGoal(w http.ResponseWriter, r *http.Request) {
	id, ok := s.userID(w, r)
	if !ok {
		return
	}
	g, ok := s.decodeGoal(w, r)
	if !ok {
		return
	}
	if !s.storeOK(w, s.profiles.SetGoal(r.Context(), id, g)) {
		return
	}
	s.writeProfile(w, r, id, http.StatusOK)
}

// decodeGoal reads and validates a goal body; a bad one is a 400.
func (s *Server) decodeGoal(w http.ResponseWriter, r *http.Request) (profile.Goal, bool) {
	var req struct {
		Kind    string `json:"kind"`
		RoleID  string `json:"role_id"`
		Project string `json:"project"`
		SkillID int    `json:"skill_id"`
	}
	if !s.decode(w, r, &req) {
		return profile.Goal{}, false
	}
	g, err := profile.Goal{Kind: profile.GoalKind(req.Kind), RoleID: req.RoleID, Project: req.Project, SkillID: req.SkillID}.
		Clean(s.graph, s.roles)
	if err != nil {
		s.writeError(w, http.StatusBadRequest, err)
		return profile.Goal{}, false
	}
	return g, true
}

// userID parses the {id} path value; a malformed id is a 400.
func (s *Server) userID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		s.writeError(w, http.StatusBadRequest, fmt.Errorf("user id %q is not a number", r.PathValue("id")))
		return 0, false
	}
	return id, true
}

// skillID parses the {skillID} path value: 400 if malformed, 404 if the skill
// is not in the graph.
func (s *Server) skillID(w http.ResponseWriter, r *http.Request) (int, bool) {
	raw := r.PathValue("skillID")
	id, err := strconv.Atoi(raw)
	if err != nil {
		s.writeError(w, http.StatusBadRequest, fmt.Errorf("skill id %q is not a number", raw))
		return 0, false
	}
	if _, ok := s.graph.Skill(id); !ok {
		s.writeError(w, http.StatusNotFound, fmt.Errorf("skill %d does not exist", id))
		return 0, false
	}
	return id, true
}

// decode reads one JSON object from the body into v, rejecting unknown
// fields, trailing data and bodies over maxBodyBytes.
func (s *Server) decode(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		s.writeError(w, http.StatusBadRequest, fmt.Errorf("invalid JSON body: %w", err))
		return false
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		s.writeError(w, http.StatusBadRequest, fmt.Errorf("invalid JSON body: more than one value"))
		return false
	}
	return true
}

// statusOf maps a store error to an HTTP status: 404 for a missing user or
// step, 409 for an obsolete step or coaching a step that is not todo, 500
// otherwise.
func statusOf(err error) int {
	switch {
	case errors.Is(err, store.ErrNotFound):
		return http.StatusNotFound
	case errors.Is(err, store.ErrStepObsolete), errors.Is(err, errStepNotTodo):
		return http.StatusConflict
	default:
		return http.StatusInternalServerError
	}
}

// storeOK turns a store error into a JSON error response (see statusOf). It
// reports whether there was no error.
func (s *Server) storeOK(w http.ResponseWriter, err error) bool {
	if err == nil {
		return true
	}
	if status := statusOf(err); status != http.StatusInternalServerError {
		s.writeError(w, status, err)
	} else {
		s.serverError(w, err)
	}
	return false
}

func (s *Server) writeProfile(w http.ResponseWriter, r *http.Request, id int64, status int) {
	v, err := s.profileView(r.Context(), id)
	if !s.storeOK(w, err) {
		return
	}
	s.writeJSON(w, status, v)
}

// profileView loads a profile in its JSON shape, also used by the pages.
func (s *Server) profileView(ctx context.Context, id int64) (profileJSON, error) {
	p, err := s.profiles.Profile(ctx, id)
	if err != nil {
		return profileJSON{}, err
	}
	return toProfileJSON(p, s.graph, s.roles), nil
}

func toProfileJSON(p profile.Profile, g *skills.Graph, rs []roles.Role) profileJSON {
	out := profileJSON{ID: p.ID, Name: p.Name, Skills: make([]skillJSON, 0, len(p.Skills))}
	for _, sl := range p.Skills {
		sk, _ := g.Skill(sl.SkillID)
		out.Skills = append(out.Skills, skillJSON{
			SkillID: sl.SkillID, Name: sk.Name, Level: sl.Level,
			LevelName: skills.LevelName(sl.Level), Years: sl.Years,
		})
	}
	if p.Goal != nil {
		gj := goalJSON{Kind: string(p.Goal.Kind), RoleID: p.Goal.RoleID, Project: p.Goal.Project, SkillID: p.Goal.SkillID}
		if role, ok := roles.Find(rs, p.Goal.RoleID); ok {
			gj.RoleName = role.Name
		}
		if sk, ok := g.Skill(p.Goal.SkillID); ok {
			gj.SkillName = sk.Name
		}
		gj.Picks = toPicksJSON(g, p.Picks)
		out.Goal = &gj
	}
	return out
}

func (s *Server) writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		s.logger.Error("write response", "err", err)
	}
}

func (s *Server) writeError(w http.ResponseWriter, status int, err error) {
	s.writeJSON(w, status, errorJSON{Error: err.Error()})
}

// serverError logs the cause and returns a generic message, so internal
// details never reach the client.
func (s *Server) serverError(w http.ResponseWriter, err error) {
	s.logger.Error("internal error", "err", err)
	s.writeJSON(w, http.StatusInternalServerError, errorJSON{Error: "internal error"})
}
