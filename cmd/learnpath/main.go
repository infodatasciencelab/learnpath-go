// Command learnpath runs the learning-path service. For now it loads and
// validates the embedded data; the HTTP server comes in M2.
package main

import (
	"log/slog"
	"os"

	learnpath "github.com/infodatasciencelab/learnpath-go"
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))
	if err := run(logger); err != nil {
		logger.Error("startup failed", "err", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	d, err := learnpath.Load()
	if err != nil {
		return err
	}
	logger.Info("data loaded",
		"skills", d.Graph.Len(), "roles", len(d.Roles), "eval_cases", len(d.Cases))
	return nil
}
