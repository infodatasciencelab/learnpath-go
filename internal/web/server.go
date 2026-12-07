// Package web serves the JSON API under /api. The HTML pages come in M6.
package web

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/infodatasciencelab/learnpath-go/internal/profile"
	"github.com/infodatasciencelab/learnpath-go/internal/roadmap"
	"github.com/infodatasciencelab/learnpath-go/internal/roles"
	"github.com/infodatasciencelab/learnpath-go/internal/skills"
)

// Profiles is the storage the handlers need. *store.Store implements it.
type Profiles interface {
	CreateUser(ctx context.Context, name string) (int64, error)
	Profile(ctx context.Context, userID int64) (profile.Profile, error)
	SetSkill(ctx context.Context, userID int64, sl profile.SkillLevel) error
	DeleteSkill(ctx context.Context, userID int64, skillID int) error
	SetGoal(ctx context.Context, userID int64, g profile.Goal) error
	SetOverride(ctx context.Context, userID int64, o profile.Override) error
	DeleteOverride(ctx context.Context, userID int64, skillID int) error
	Path(ctx context.Context, userID int64) ([]roadmap.Step, error)
	SavePath(ctx context.Context, userID int64, steps []roadmap.Step) error
	CompleteStep(ctx context.Context, userID int64, skillID int) error
}

// Server holds the handlers' dependencies.
type Server struct {
	profiles Profiles
	graph    *skills.Graph
	roles    []roles.Role
	logger   *slog.Logger
}

// New returns a Server. Nothing is shared between Servers.
func New(profiles Profiles, graph *skills.Graph, rs []roles.Role, logger *slog.Logger) *Server {
	return &Server{profiles: profiles, graph: graph, roles: rs, logger: logger}
}

// Handler returns the routes, wrapped in request logging.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/users", s.createUser)
	mux.HandleFunc("GET /api/users/{id}", s.getUser)
	mux.HandleFunc("PUT /api/users/{id}/skills/{skillID}", s.putSkill)
	mux.HandleFunc("DELETE /api/users/{id}/skills/{skillID}", s.deleteSkill)
	mux.HandleFunc("PUT /api/users/{id}/goal", s.putGoal)
	mux.HandleFunc("GET /api/users/{id}/gap", s.getGap)
	mux.HandleFunc("PUT /api/users/{id}/gap/manual/{skillID}", s.putManual)
	mux.HandleFunc("DELETE /api/users/{id}/gap/manual/{skillID}", s.deleteManual)
	mux.HandleFunc("GET /api/users/{id}/path", s.getPath)
	mux.HandleFunc("POST /api/users/{id}/path", s.postPath)
	mux.HandleFunc("POST /api/users/{id}/path/steps/{skillID}/done", s.completeStep)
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
