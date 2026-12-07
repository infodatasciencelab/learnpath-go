package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunFormatsGoFiles(t *testing.T) {
	const (
		messy  = "package p\n\nfunc f() {\nx:=1\n_ = x\n}\n"
		clean  = "package p\n\nfunc f() {\n\tx := 1\n\t_ = x\n}\n"
		broken = "package p\n\nfunc f() {\n"
	)
	tests := []struct {
		name    string
		file    string
		content string
		want    string // file content after run
		wantErr bool
	}{
		{name: "unformatted Go file is formatted", file: "a.go", content: messy, want: clean},
		{name: "formatted Go file is unchanged", file: "a.go", content: clean, want: clean},
		{name: "non-Go file is ignored", file: "notes.md", content: messy, want: messy},
		{name: "Go file with syntax error is left alone", file: "a.go", content: broken, want: broken, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), tt.file)
			if err := os.WriteFile(path, []byte(tt.content), 0o644); err != nil {
				t.Fatal(err)
			}

			err := run(strings.NewReader(hookPayload(t, path)))
			if (err != nil) != tt.wantErr {
				t.Fatalf("run() error = %v, wantErr %v", err, tt.wantErr)
			}

			got, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != tt.want {
				t.Errorf("file content = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestRunInputErrors(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		wantErr bool
	}{
		{name: "tool without file_path", input: `{"tool_name":"Bash","tool_input":{"command":"ls"}}`},
		{name: "missing Go file", input: hookPayload(t, filepath.Join(t.TempDir(), "gone.go")), wantErr: true},
		{name: "invalid JSON", input: `{`, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := run(strings.NewReader(tt.input))
			if (err != nil) != tt.wantErr {
				t.Errorf("run() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

// hookPayload returns the JSON Claude Code sends to a PostToolUse hook
// after an Edit of path. json.Marshal escapes Windows backslashes.
func hookPayload(t *testing.T, path string) string {
	t.Helper()
	b, err := json.Marshal(map[string]any{
		"tool_name":  "Edit",
		"tool_input": map[string]string{"file_path": path},
	})
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
