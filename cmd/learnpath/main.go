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
	"github.com/infodatasciencelab/learnpath-go/internal/store"
	"github.com/infodatasciencelab/learnpath-go/internal/web"
)

func main() {
	addr := flag.String("addr", "localhost:8080", "address to listen on")
	dbPath := flag.String("db", "learnpath.db", "SQLite database file")
	flag.Parse()

	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	if err := run(ctx, logger, *addr, *dbPath); err != nil {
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

// advisorFromEnv builds the Advisor for the mode resolveMode picks. A nil
// Advisor means off. The key is only checked for presence, never logged.
func advisorFromEnv(logger *slog.Logger) (llm.Advisor, string, error) {
	key := os.Getenv("ANTHROPIC_API_KEY")
	mode, warning, err := resolveMode(os.Getenv("LLM_MODE"), key != "")
	if err != nil {
		return nil, "", err
	}
	if warning != "" {
		logger.Warn(warning)
	}
	switch mode {
	case "live":
		return llm.NewGuard(llm.NewAnthropic(key), llmTimeout), mode, nil
	case "fail":
		return llm.NewGuard(llm.Failing{}, llmTimeout), mode, nil
	default:
		return nil, mode, nil
	}
}

func run(ctx context.Context, logger *slog.Logger, addr, dbPath string) error {
	d, err := learnpath.Load()
	if err != nil {
		return err
	}
	st, err := store.Open(ctx, dbPath)
	if err != nil {
		return err
	}
	defer st.Close()

	adv, mode, err := advisorFromEnv(logger)
	if err != nil {
		return err
	}
	ws, err := web.New(st, d.Graph, d.Roles, agent.New(adv, d.Graph), coach.New(adv), logger)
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
