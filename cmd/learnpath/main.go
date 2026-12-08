// Command learnpath runs the learning-path service: a JSON API under /api and
// HTML pages from / (open http://localhost:8080 by default).
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"time"

	learnpath "github.com/infodatasciencelab/learnpath-go"
	"github.com/infodatasciencelab/learnpath-go/internal/agent"
	"github.com/infodatasciencelab/learnpath-go/internal/coach"
	"github.com/infodatasciencelab/learnpath-go/internal/llm"
	"github.com/infodatasciencelab/learnpath-go/internal/profile"
	"github.com/infodatasciencelab/learnpath-go/internal/skills"
	"github.com/infodatasciencelab/learnpath-go/internal/store"
	"github.com/infodatasciencelab/learnpath-go/internal/web"
)

func main() {
	addr := flag.String("addr", "localhost:8080", "address to listen on")
	dbPath := flag.String("db", "learnpath.db", "SQLite database file")
	seedDemo := flag.Bool("seed", false, "create a demo user (a Python developer aiming at the backend-go role) if the database has no users")
	flag.Parse()

	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	if err := run(ctx, logger, *addr, *dbPath, *seedDemo); err != nil {
		logger.Error("server stopped", "err", err)
		os.Exit(1)
	}
}

// llmTimeout is the deadline of one model call (the SDK retries once more).
const llmTimeout = 20 * time.Second

// resolveMode turns LLM_MODE (env) and whether an API key is set into the mode
// the server runs in: "live" (the Anthropic API), "off" (no model) or "fail"
// (every call fails, to show the fallback). Unset means live when a key is
// set and off otherwise, so a judge who sets the key gets the agent. A
// non-empty warning means the mode asked for could not be used.
func resolveMode(env string, hasKey bool) (mode, warning string, err error) {
	switch env {
	case "":
		if hasKey {
			return "live", "", nil
		}
		return "off", "", nil
	case "off", "fail":
		return env, "", nil
	case "live":
		if !hasKey {
			return "off", "LLM_MODE=live but ANTHROPIC_API_KEY is not set; the agent uses the keyword fallback", nil
		}
		return "live", "", nil
	default:
		return "", "", fmt.Errorf("LLM_MODE=%q: want live, off or fail, or leave it unset", env)
	}
}

// aiMode is what the pages' badge shows for a resolved mode. Off splits in
// two: asked for with LLM_MODE=off, or forced by a missing key.
func aiMode(env, mode string, hasKey bool) web.AIMode {
	switch {
	case mode == "live":
		return web.AILive
	case mode == "fail":
		return web.AIFail
	case !hasKey && env != "off":
		return web.AIOffNoKey
	default:
		return web.AIOff
	}
}

// advisorFromEnv builds the Advisor for the mode resolveMode picks. A nil
// Advisor means off. The key is only checked for presence, never logged.
func advisorFromEnv(logger *slog.Logger) (llm.Advisor, web.AIMode, error) {
	key := os.Getenv("ANTHROPIC_API_KEY")
	env := os.Getenv("LLM_MODE")
	mode, warning, err := resolveMode(env, key != "")
	if err != nil {
		return nil, "", err
	}
	if warning != "" {
		logger.Warn(warning)
	}
	badge := aiMode(env, mode, key != "")
	switch mode {
	case "live":
		return llm.NewGuard(llm.NewAnthropic(key), llmTimeout), badge, nil
	case "fail":
		return llm.NewGuard(llm.Failing{}, llmTimeout), badge, nil
	default:
		return nil, badge, nil
	}
}

// The demo user that -seed creates: a Python developer whose goal is the
// backend-go role, the persona the app was built for.
const (
	demoName = "Demo: Python developer"
	demoRole = "backend-go"
)

type demoSkill struct {
	name         string
	level, years int
}

func demoSkills() []demoSkill {
	return []demoSkill{{"Python", 4, 8}, {"SQL", 3, 5}, {"Git", 3, 6}, {"Docker", 2, 2}}
}

// seed creates the demo user if the store has no users yet. It reports the new
// user's id, or 0 when the store already had users.
func seed(ctx context.Context, st *store.Store, g *skills.Graph) (int64, error) {
	users, err := st.ListUsers(ctx)
	if err != nil {
		return 0, err
	}
	if len(users) > 0 {
		return 0, nil
	}
	id, err := st.CreateUser(ctx, demoName)
	if err != nil {
		return 0, err
	}
	for _, s := range demoSkills() {
		sk, ok := g.Lookup(s.name)
		if !ok {
			return 0, fmt.Errorf("seed: skill %q is not in the graph", s.name)
		}
		if err := st.SetSkill(ctx, id, profile.SkillLevel{SkillID: sk.ID, Level: s.level, Years: s.years}); err != nil {
			return 0, fmt.Errorf("seed: %w", err)
		}
	}
	if err := st.SetGoal(ctx, id, profile.Goal{Kind: profile.GoalRole, RoleID: demoRole}); err != nil {
		return 0, fmt.Errorf("seed: %w", err)
	}
	return id, nil
}

func run(ctx context.Context, logger *slog.Logger, addr, dbPath string, seedDemo bool) error {
	d, err := learnpath.Load()
	if err != nil {
		return err
	}
	st, err := store.Open(ctx, dbPath)
	if err != nil {
		return err
	}
	defer st.Close()

	if seedDemo {
		id, err := seed(ctx, st, d.Graph)
		if err != nil {
			return err
		}
		if id != 0 {
			logger.Info("seeded the demo user", "user", id, "open", fmt.Sprintf("/users/%d", id))
		} else {
			logger.Info("-seed: the database already has users; nothing added")
		}
	}

	adv, mode, err := advisorFromEnv(logger)
	if err != nil {
		return err
	}
	ws, err := web.New(st, d.Graph, d.Roles, agent.New(adv, d.Graph), coach.New(adv), mode, logger)
	if err != nil {
		return err
	}
	srv := &http.Server{
		Addr:              addr,
		Handler:           ws.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
	}
	// Bind first, so "listening" is logged only once the port is ours.
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("listen: %w", err)
	}
	errc := make(chan error, 1)
	go func() { errc <- srv.Serve(ln) }()
	logger.Info("listening", "addr", ln.Addr().String(), "db", dbPath,
		"skills", d.Graph.Len(), "roles", len(d.Roles), "llm_mode", mode)

	select {
	case err := <-errc:
		return fmt.Errorf("listen: %w", err)
	case <-ctx.Done():
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("shutdown: %w", err)
	}
	logger.Info("shut down")
	return nil
}
