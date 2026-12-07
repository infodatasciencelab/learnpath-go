// Command gofmthook is a Claude Code PostToolUse hook. It reads the hook
// payload from stdin and formats the edited file in gofmt style when it is
// Go code. It always exits 0: a problem is reported on stderr, so the hook
// can never block or undo an edit.
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"go/format"
	"io"
	"os"
	"strings"
)

// payload is the part of the hook input this command needs.
type payload struct {
	ToolInput struct {
		FilePath string `json:"file_path"`
	} `json:"tool_input"`
}

func main() {
	if err := run(os.Stdin); err != nil {
		fmt.Fprintln(os.Stderr, "gofmthook:", err)
	}
}

// run formats the Go file named in the hook payload read from r.
// It returns nil when the payload names no Go file.
func run(r io.Reader) error {
	var p payload
	if err := json.NewDecoder(r).Decode(&p); err != nil {
		return fmt.Errorf("decode payload: %w", err)
	}
	if !strings.HasSuffix(p.ToolInput.FilePath, ".go") {
		return nil
	}
	return formatFile(p.ToolInput.FilePath)
}

// formatFile rewrites the file at path in gofmt style. A file that is
// already formatted, or that does not parse, is left untouched.
func formatFile(path string) error {
	src, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read %s: %w", path, err)
	}
	out, err := format.Source(src)
	if err != nil {
		return fmt.Errorf("format %s: %w", path, err)
	}
	if bytes.Equal(src, out) {
		return nil
	}
	// The file exists, so WriteFile keeps its permissions; 0o644 is unused.
	if err := os.WriteFile(path, out, 0o644); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	return nil
}
