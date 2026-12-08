// Package web serves the JSON API under /api and the HTML pages, which offer
// the same use cases, under /users.
package web

import (
	"cmp"
	"context"
	"embed"
	"fmt"
	"html/template"
	"log/slog"
	"net/http"
	"slices"
	"time"

	"github.com/infodatasciencelab/learnpath-go/internal/agent"
	"github.com/infodatasciencelab/learnpath-go/internal/coach"
	"github.com/infodatasciencelab/learnpath-go/internal/profile"
	"github.com/infodatasciencelab/learnpath-go/internal/roadmap"
	"github.com/infodatasciencelab/learnpath-go/internal/roles"
	"github.com/infodatasciencelab/learnpath-go/internal/skills"
	"github.com/infodatasciencelab/learnpath-go/internal/store"
)

//go:embed templates/*.html
var templateFiles embed.FS

// Profiles is the storage the handlers need. *store.Store implements it.
type Profiles interface {
	CreateUser(ctx context.Context, name string) (int64, error)
	ListUsers(ctx context.Context) ([]store.User, error)
	Profile(ctx context.Context, userID int64) (profile.Profile, error)
	SetSkill(ctx context.Context, userID int64, sl profile.SkillLevel) error
	DeleteSkill(ctx context.Context, userID int64, skillID int) error
	SetGoal(ctx context.Context, userID int64, g profile.Goal) error
	SetOverride(ctx context.Context, userID int64, o profile.Override) error
	DeleteOverride(ctx context.Context, userID int64, skillID int) error
	Path(ctx context.Context, userID int64) ([]roadmap.Step, error)
	SavePath(ctx context.Context, userID int64, steps []roadmap.Step) error
	CompleteStep(ctx context.Context, userID int64, skillID int) error
	SetPicks(ctx context.Context, userID int64, picks []profile.GoalSkill) error
	SetCoaching(ctx context.Context, userID int64, c store.Coaching) error
	Coaching(ctx context.Context, userID int64) ([]store.Coaching, error)
}

// SkillPicker picks the skills a project needs. *agent.Agent implements it;
// it never fails, falling back to keyword search.
type SkillPicker interface {
	Pick(ctx context.Context, project string) agent.Result
}

// Coacher writes advice for a path step. *coach.Coach implements it; it never
// fails, falling back to a fixed text.
type Coacher interface {
	Advise(ctx context.Context, in coach.Input) coach.Result
}

// AIMode is the LLM mode the server started with. Every page shows it in a
// badge; it is configuration, not a health check.
type AIMode string

const (
	AILive     AIMode = "live"
	AIOff      AIMode = "off"        // LLM_MODE=off
	AIOffNoKey AIMode = "off-no-key" // off because ANTHROPIC_API_KEY is not set
	AIFail     AIMode = "fail"       // every model call fails, to show the fallback
)

// aiBadge is the nav badge's CSS class and text. The text names the mode, so
// the colour is never the only signal.
type aiBadge struct {
	Class, Text string
}

func badgeFor(m AIMode) (aiBadge, error) {
	switch m {
	case AILive:
		return aiBadge{"ai-live", "AI: live"}, nil
	case AIOff:
		return aiBadge{"ai-off", "AI: off"}, nil
	case AIOffNoKey:
		return aiBadge{"ai-off", "AI: off (no API key)"}, nil
	case AIFail:
		return aiBadge{"ai-fail", "AI: fail (simulated failure)"}, nil
	}
	return aiBadge{}, fmt.Errorf("unknown AI mode %q", m)
}

// Server holds the handlers' dependencies. It is read-only after New.
type Server struct {
	profiles Profiles
	graph    *skills.Graph
	roles    []roles.Role
	picker   SkillPicker
	coacher  Coacher
	badge    aiBadge
	logger   *slog.Logger
	pages    map[string]*template.Template
	byName   []skills.Skill // every skill sorted by name, for the forms
}

// New returns a Server, with its page templates parsed. Nothing is shared
// between Servers.
func New(profiles Profiles, graph *skills.Graph, rs []roles.Role, picker SkillPicker, coacher Coacher, mode AIMode, logger *slog.Logger) (*Server, error) {
	badge, err := badgeFor(mode)
	if err != nil {
		return nil, err
	}
	s := &Server{profiles: profiles, graph: graph, roles: rs, picker: picker, coacher: coacher, badge: badge, logger: logger, pages: map[string]*template.Template{}}
	funcs := template.FuncMap{"levelName": skills.LevelName, "add1": func(i int) int { return i + 1 }}
	for _, name := range []string{"home", "profile", "gap", "path", "error"} {
		t, err := template.New("layout.html").Funcs(funcs).ParseFS(templateFiles, "templates/layout.html", "templates/"+name+".html")
		if err != nil {
			return nil, fmt.Errorf("parse template %s: %w", name, err)
		}
		s.pages[name] = t
	}
	s.byName = graph.All()
	slices.SortFunc(s.byName, func(a, b skills.Skill) int { return cmp.Compare(a.Name, b.Name) })
	return s, nil
}

// Handler returns the routes, wrapped in request logging.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/users", s.createUser)
	mux.HandleFunc("GET /api/users/{id}", s.getUser)
	mux.HandleFunc("PUT /api/users/{id}/skills/{skillID}", s.putSkill)
	mux.HandleFunc("DELETE /api/users/{id}/skills/{skillID}", s.deleteSkill)
	mux.HandleFunc("PUT /api/users/{id}/goal", s.putGoal)
	mux.HandleFunc("POST /api/users/{id}/goal/skills", s.pickSkills)
	mux.HandleFunc("POST /api/users/{id}/goal/preview", s.previewGoal)
	mux.HandleFunc("GET /api/users/{id}/gap", s.getGap)
	mux.HandleFunc("PUT /api/users/{id}/gap/manual/{skillID}", s.putManual)
	mux.HandleFunc("DELETE /api/users/{id}/gap/manual/{skillID}", s.deleteManual)
	mux.HandleFunc("GET /api/users/{id}/path", s.getPath)
	mux.HandleFunc("POST /api/users/{id}/path", s.postPath)
	mux.HandleFunc("POST /api/users/{id}/path/steps/{skillID}/done", s.completeStep)
	mux.HandleFunc("POST /api/users/{id}/path/steps/{skillID}/coach", s.coachStep)

	// Pages: GET renders, POST changes and redirects (303) back to a page.
	mux.HandleFunc("GET /{$}", s.homePage)
	mux.HandleFunc("POST /users", s.createUserForm)
	mux.HandleFunc("GET /users/{id}", s.profilePage)
	mux.HandleFunc("POST /users/{id}/skills", s.setSkillForm)
	mux.HandleFunc("POST /users/{id}/skills/{skillID}/delete", s.deleteSkillForm)
	mux.HandleFunc("POST /users/{id}/goal", s.setGoalForm)
	mux.HandleFunc("POST /users/{id}/goal/skills", s.pickSkillsForm)
	mux.HandleFunc("GET /users/{id}/gap", s.gapPage)
	mux.HandleFunc("POST /users/{id}/gap/manual", s.setManualForm)
	mux.HandleFunc("POST /users/{id}/gap/manual/{skillID}/undo", s.undoManualForm)
	mux.HandleFunc("GET /users/{id}/path", s.pathPage)
	mux.HandleFunc("POST /users/{id}/path", s.rebuildPathForm)
	mux.HandleFunc("POST /users/{id}/path/preview", s.previewGoalForm)
	mux.HandleFunc("GET /users/{id}/path.md", s.exportPath)
	mux.HandleFunc("POST /users/{id}/path/steps/{skillID}/done", s.completeStepForm)
	mux.HandleFunc("POST /users/{id}/path/steps/{skillID}/coach", s.coachStepForm)
	return s.logRequests(mux)
}

// statusRecorder remembers the status code for the request log.
type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

func (s *Server) logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		s.logger.Info("request", "method", r.Method, "path", r.URL.Path,
			"status", rec.status, "duration", time.Since(start).Round(time.Microsecond))
	})
}
