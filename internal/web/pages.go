package web

import (
	"bytes"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/infodatasciencelab/learnpath-go/internal/profile"
	"github.com/infodatasciencelab/learnpath-go/internal/roles"
	"github.com/infodatasciencelab/learnpath-go/internal/skills"
	"github.com/infodatasciencelab/learnpath-go/internal/store"
)

// pageData is what every page template receives. The views are the same
// shapes the JSON API returns, so pages and API show the same thing.
type pageData struct {
	Title   string
	UserID  int64
	Users   []store.User
	Profile *profileJSON
	Gap     *gapJSON
	Path    *pathJSON
	Preview *previewJSON
	Skills  []skills.Skill // sorted by name, for the select boxes
	Roles   []roles.Role
	Levels  []int
	Error   string
	AI      aiBadge // the mode the server started with; rendering never calls the model
}

func (s *Server) newPage(title string, userID int64) pageData {
	return pageData{Title: title, UserID: userID, AI: s.badge, Skills: s.byName, Roles: s.roles,
		Levels: []int{1, 2, 3, 4, 5}}
}

// render executes a page into a buffer first, so a template error becomes a
// clean 500 instead of a half-written page.
func (s *Server) render(w http.ResponseWriter, status int, page string, data pageData) {
	var buf bytes.Buffer
	if err := s.pages[page].Execute(&buf, data); err != nil {
		s.logger.Error("render page", "page", page, "err", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if _, err := buf.WriteTo(w); err != nil {
		s.logger.Error("write page", "err", err)
	}
}

// pageError renders the error page. Internal errors are logged and shown
// with a generic message.
func (s *Server) pageError(w http.ResponseWriter, status int, err error) {
	msg := err.Error()
	if status == http.StatusInternalServerError {
		s.logger.Error("internal error", "err", err)
		msg = "internal error"
	}
	data := s.newPage("Error", 0)
	data.Error = msg
	s.render(w, status, "error", data)
}

func (s *Server) storeFailed(w http.ResponseWriter, err error) bool {
	if err == nil {
		return false
	}
	s.pageError(w, statusOf(err), err)
	return true
}

// pathInt parses a path value; a malformed one is a 400.
func (s *Server) pathInt(w http.ResponseWriter, r *http.Request, name string) (int64, bool) {
	v, err := strconv.ParseInt(r.PathValue(name), 10, 64)
	if err != nil {
		s.pageError(w, http.StatusBadRequest, fmt.Errorf("%s %q is not a number", name, r.PathValue(name)))
		return 0, false
	}
	return v, true
}

// parseForm reads a form body of at most maxBodyBytes.
func (s *Server) parseForm(w http.ResponseWriter, r *http.Request) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	if err := r.ParseForm(); err != nil {
		s.pageError(w, http.StatusBadRequest, fmt.Errorf("invalid form: %w", err))
		return false
	}
	return true
}

// formInt reads an integer form field; an empty optional field is 0.
func formInt(r *http.Request, name string, optional bool) (int, error) {
	raw := strings.TrimSpace(r.PostFormValue(name))
	if raw == "" && optional {
		return 0, nil
	}
	v, err := strconv.Atoi(raw)
	if err != nil {
		return 0, fmt.Errorf("%s %q is not a number", name, raw)
	}
	return v, nil
}

// formSkill reads a skill id form field and checks the skill exists.
func (s *Server) formSkill(r *http.Request, name string) (int, error) {
	id, err := formInt(r, name, false)
	if err != nil {
		return 0, err
	}
	if _, ok := s.graph.Skill(id); !ok {
		return 0, fmt.Errorf("skill %d does not exist", id)
	}
	return id, nil
}

func redirect(w http.ResponseWriter, r *http.Request, format string, args ...any) {
	http.Redirect(w, r, fmt.Sprintf(format, args...), http.StatusSeeOther)
}

func (s *Server) homePage(w http.ResponseWriter, r *http.Request) {
	users, err := s.profiles.ListUsers(r.Context())
	if s.storeFailed(w, err) {
		return
	}
	data := s.newPage("Learning paths", 0)
	data.Users = users
	s.render(w, http.StatusOK, "home", data)
}

func (s *Server) createUserForm(w http.ResponseWriter, r *http.Request) {
	if !s.parseForm(w, r) {
		return
	}
	name, err := profile.CleanName(r.PostFormValue("name"))
	if err != nil {
		s.pageError(w, http.StatusBadRequest, err)
		return
	}
	id, err := s.profiles.CreateUser(r.Context(), name)
	if s.storeFailed(w, err) {
		return
	}
	redirect(w, r, "/users/%d", id)
}

func (s *Server) profilePage(w http.ResponseWriter, r *http.Request) {
	id, ok := s.pathInt(w, r, "id")
	if !ok {
		return
	}
	v, err := s.profileView(r.Context(), id)
	if s.storeFailed(w, err) {
		return
	}
	data := s.newPage("Profile", id)
	data.Profile = &v
	s.render(w, http.StatusOK, "profile", data)
}

func (s *Server) setSkillForm(w http.ResponseWriter, r *http.Request) {
	id, ok := s.pathInt(w, r, "id")
	if !ok || !s.parseForm(w, r) {
		return
	}
	skillID, err := s.formSkill(r, "skill_id")
	if err != nil {
		s.pageError(w, http.StatusBadRequest, err)
		return
	}
	level, err := formInt(r, "level", false)
	if err != nil {
		s.pageError(w, http.StatusBadRequest, err)
		return
	}
	years, err := formInt(r, "years", true)
	if err != nil {
		s.pageError(w, http.StatusBadRequest, err)
		return
	}
	if err := profile.CheckLevel(level, years); err != nil {
		s.pageError(w, http.StatusBadRequest, err)
		return
	}
	if s.storeFailed(w, s.profiles.SetSkill(r.Context(), id, profile.SkillLevel{SkillID: skillID, Level: level, Years: years})) {
		return
	}
	redirect(w, r, "/users/%d", id)
}

func (s *Server) deleteSkillForm(w http.ResponseWriter, r *http.Request) {
	id, ok := s.pathInt(w, r, "id")
	if !ok {
		return
	}
	skillID, ok := s.pathInt(w, r, "skillID")
	if !ok {
		return
	}
	if s.storeFailed(w, s.profiles.DeleteSkill(r.Context(), id, int(skillID))) {
		return
	}
	redirect(w, r, "/users/%d", id)
}

func (s *Server) setGoalForm(w http.ResponseWriter, r *http.Request) {
	id, ok := s.pathInt(w, r, "id")
	if !ok || !s.parseForm(w, r) {
		return
	}
	g, ok := s.formGoal(w, r)
	if !ok {
		return
	}
	if s.storeFailed(w, s.profiles.SetGoal(r.Context(), id, g)) {
		return
	}
	redirect(w, r, "/users/%d", id)
}

// formGoal reads and validates a goal from a parsed form; a bad one is a 400.
func (s *Server) formGoal(w http.ResponseWriter, r *http.Request) (profile.Goal, bool) {
	skillID, err := formInt(r, "skill_id", true)
	if err != nil {
		s.pageError(w, http.StatusBadRequest, err)
		return profile.Goal{}, false
	}
	g, err := profile.Goal{
		Kind:    profile.GoalKind(r.PostFormValue("kind")),
		RoleID:  r.PostFormValue("role_id"),
		Project: r.PostFormValue("project"),
		SkillID: skillID,
	}.Clean(s.graph, s.roles)
	if err != nil {
		s.pageError(w, http.StatusBadRequest, err)
		return profile.Goal{}, false
	}
	return g, true
}

func (s *Server) gapPage(w http.ResponseWriter, r *http.Request) {
	id, ok := s.pathInt(w, r, "id")
	if !ok {
		return
	}
	v, err := s.gapView(r.Context(), id)
	if s.storeFailed(w, err) {
		return
	}
	data := s.newPage("Gap", id)
	data.Gap = &v
	s.render(w, http.StatusOK, "gap", data)
}

func (s *Server) setManualForm(w http.ResponseWriter, r *http.Request) {
	id, ok := s.pathInt(w, r, "id")
	if !ok || !s.parseForm(w, r) {
		return
	}
	skillID, err := s.formSkill(r, "skill_id")
	if err != nil {
		s.pageError(w, http.StatusBadRequest, err)
		return
	}
	level, err := formInt(r, "level", true)
	if err != nil {
		s.pageError(w, http.StatusBadRequest, err)
		return
	}
	o, err := parseOverride(skillID, r.PostFormValue("action"), level)
	if err != nil {
		s.pageError(w, http.StatusBadRequest, err)
		return
	}
	if s.storeFailed(w, s.profiles.SetOverride(r.Context(), id, o)) {
		return
	}
	redirect(w, r, "/users/%d/gap", id)
}

func (s *Server) undoManualForm(w http.ResponseWriter, r *http.Request) {
	id, ok := s.pathInt(w, r, "id")
	if !ok {
		return
	}
	skillID, ok := s.pathInt(w, r, "skillID")
	if !ok {
		return
	}
	if s.storeFailed(w, s.profiles.DeleteOverride(r.Context(), id, int(skillID))) {
		return
	}
	redirect(w, r, "/users/%d/gap", id)
}

func (s *Server) pathPage(w http.ResponseWriter, r *http.Request) {
	id, ok := s.pathInt(w, r, "id")
	if !ok {
		return
	}
	v, err := s.pathView(r.Context(), id)
	if s.storeFailed(w, err) {
		return
	}
	data := s.newPage("Learning path", id)
	data.Path = &v
	s.render(w, http.StatusOK, "path", data)
}

// rebuildPathForm renders the path page directly, so the summary of changes
// can be shown; rebuilding again is harmless.
func (s *Server) rebuildPathForm(w http.ResponseWriter, r *http.Request) {
	id, ok := s.pathInt(w, r, "id")
	if !ok {
		return
	}
	v, err := s.rebuildPath(r.Context(), id)
	if s.storeFailed(w, err) {
		return
	}
	data := s.newPage("Learning path", id)
	data.Path = &v
	s.render(w, http.StatusOK, "path", data)
}

func (s *Server) completeStepForm(w http.ResponseWriter, r *http.Request) {
	id, ok := s.pathInt(w, r, "id")
	if !ok {
		return
	}
	skillID, ok := s.pathInt(w, r, "skillID")
	if !ok {
		return
	}
	if s.storeFailed(w, s.profiles.CompleteStep(r.Context(), id, int(skillID))) {
		return
	}
	redirect(w, r, "/users/%d/path", id)
}
