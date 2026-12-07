// Command learnpath runs the learning-path service: a JSON API under /api and
// HTML pages from / (open http://localhost:8080 by default).
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"time"

	learnpath "github.com/infodatasciencelab/learnpath-go"
	"github.com/infodatasciencelab/learnpath-go/internal/agent"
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

// advisorFromEnv selects the model from LLM_MODE: "live" (the Anthropic API,
// needs ANTHROPIC_API_KEY), "fail" (every call fails, to show the fallback)
// or "off" (no model; the default). A nil Advisor means off. The key is only
// checked for presence, never logged.
func advisorFromEnv(logger *slog.Logger) (llm.Advisor, string, error) {
	mode := os.Getenv("LLM_MODE")
	switch mode {
	case "", "off":
		return nil, "off", nil
	case "fail":
		return llm.NewGuard(llm.Failing{}, llmTimeout), mode, nil
	case "live":
		key := os.Getenv("ANTHROPIC_API_KEY")
		if key == "" {
			logger.Warn("LLM_MODE=live but ANTHROPIC_API_KEY is not set; the agent uses the keyword fallback")
			return nil, "off (no API key)", nil
		}
		return llm.NewGuard(llm.NewAnthropic(key), llmTimeout), mode, nil
	default:
		return nil, "", fmt.Errorf("LLM_MODE=%q: want live, off or fail", mode)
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
	ws, err := web.New(st, d.Graph, d.Roles, agent.New(adv, d.Graph), logger)
	if err != nil {
		return err
	}
	srv := &http.Server{
		Addr:              addr,
		Handler:           ws.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
	}
	errc := make(chan error, 1)
	go func() { errc <- srv.ListenAndServe() }()
	logger.Info("listening", "addr", addr, "db", dbPath,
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
