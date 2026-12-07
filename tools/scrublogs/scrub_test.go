package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// All names, emails, keys and ids below are made up.
func TestScrub(t *testing.T) {
	tests := []struct {
		name       string
		learn      string // text the scrubber learns names from first
		extra      []string
		input      string
		want       string
		wantCounts Counts
	}{
		{name: "Windows path written in JSON, and the name elsewhere",
			input:      `{"cwd":"C:\\Users\\jdoe\\Desktop\\proj","msg":"hello jdoe"}`,
			want:       `{"cwd":"~\\Desktop\\proj","msg":"hello <user>"}`,
			wantCounts: Counts{"home": 1, "user": 1}},
		{name: "Windows path with single backslashes and forward slashes",
			input: `open C:\Users\jdoe\notes.txt and C:/Users/jdoe/go`,
			want:  `open ~\notes.txt and ~/go`, wantCounts: Counts{"home": 2}},
		{name: "Git Bash, macOS and Linux homes",
			input: `cd /c/Users/jdoe/Desktop; ls /home/jdoe/src "/Users/jdoe/x"`,
			want:  `cd ~/Desktop; ls ~/src "~/x"`, wantCounts: Counts{"home": 3}},
		{name: "Claude Code project folder name",
			learn:      `C:\Users\jdoe\x`,
			input:      `projects\C--Users-jdoe-Desktop-proj\memory`,
			want:       `projects\C--Users-<user>-Desktop-proj\memory`,
			wantCounts: Counts{"user": 1}},
		{name: "names learned from a project folder name alone",
			input: `C--Users-jdoe-Desktop-proj then jdoe again`,
			want:  `C--Users-<user>-Desktop-proj then <user> again`, wantCounts: Counts{"user": 2}},
		{name: "emails, but not the Anthropic noreply trailer",
			input:      `by mario.rossi@example.com and 12345+someone@users.noreply.github.com; Co-Authored-By: Claude <noreply@anthropic.com>`,
			want:       `by <email> and <email>; Co-Authored-By: Claude <noreply@anthropic.com>`,
			wantCounts: Counts{"email": 2}},
		{name: "API keys and tokens",
			input:      `key sk-ant-api03-AbCdEf123456_xyz and ghp_abcdefghijklmnopqrstuvwxyz0123 and AKIAABCDEFGHIJKLMNOP`,
			want:       `key <api-key> and <api-key> and <api-key>`,
			wantCounts: Counts{"api-key": 3}},
		{name: "bearer and api_key assignments",
			input:      `Authorization: Bearer abcdefghijklmnopqrstuvwxyz123456 api_key="abcdefghijklmnopqrstuvwxyz"`,
			want:       `Authorization: Bearer <api-key> api_key="<api-key>"`,
			wantCounts: Counts{"api-key": 2}},
		{name: "UUIDs and API ids",
			input:      `session 7DD5DE27-6B5A-45FB-A6B9-EB62F593AB14 msg_01AbCdEfGhIjKl toolu_01XyZaBcDeFgHi req_011CabcdEFGH`,
			want:       `session <uuid> <id> <id> <id>`,
			wantCounts: Counts{"uuid": 1, "id": 3}},
		{name: "extra names from the -name flag, any case",
			extra: []string{"Mario Rossi"}, input: `Written by MARIO ROSSI and mario rossi.`,
			want: `Written by <user> and <user>.`, wantCounts: Counts{"user": 2}},
		{name: "profile folders that are not people are kept",
			input: `C:\Users\Public\Documents and C:\Users\Default\x`,
			want:  `C:\Users\Public\Documents and C:\Users\Default\x`, wantCounts: Counts{}},
		{name: "ordinary text is unchanged",
			input: `go test ./... passed; skill_id 52 is Golang`,
			want:  `go test ./... passed; skill_id 52 is Golang`, wantCounts: Counts{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := NewScrubber(tt.extra...)
			s.Learn(tt.learn)
			s.Learn(tt.input)
			got, c := s.Scrub(tt.input)
			if got != tt.want {
				t.Errorf("Scrub:\n got  %s\n want %s", got, tt.want)
			}
			if !reflect.DeepEqual(c, tt.wantCounts) {
				t.Errorf("counts = %v, want %v", c, tt.wantCounts)
			}
		})
	}
}

func TestScrubKeepsJSONValid(t *testing.T) {
	line := `{"cwd":"C:\\Users\\jdoe\\proj","email":"jdoe@example.com","id":"msg_01AbCdEfGhIjKl","text":"key sk-ant-api03-AbCdEf123456"}`
	s := NewScrubber()
	s.Learn(line)
	got, _ := s.Scrub(line)
	if !json.Valid([]byte(got)) {
		t.Fatalf("scrubbed line is not valid JSON: %s", got)
	}
	for _, bad := range []string{"jdoe", "example.com", "msg_01", "sk-ant"} {
		if strings.Contains(got, bad) {
			t.Errorf("scrubbed line still contains %q: %s", bad, got)
		}
	}
}

func TestRun(t *testing.T) {
	dir := t.TempDir()
	in1 := filepath.Join(dir, "7dd5de27-6b5a-45fb-a6b9-eb62f593ab14.jsonl")
	in2 := filepath.Join(dir, "other.jsonl")
	write := func(path, content string) {
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatalf("write %s: %v", path, err)
		}
	}
	write(in1, `{"cwd":"C:\\Users\\jdoe\\proj"}`+"\n")
	write(in2, `{"text":"jdoe wrote to mario@example.com"}`+"\n") // the name is learned from in1
	out := filepath.Join(dir, "agent-logs")

	tests := []struct {
		name    string
		args    []string
		wantErr string
		wantOut string
	}{
		{"no files", []string{"-out", out}, "no input files", ""},
		{"no -out", []string{in1}, "-out is required", ""},
		{"check finds raw files", []string{"-check", in1, in2}, "sensitive text found", "still contains home 1"},
		{"scrub writes numbered copies", []string{"-out", out, in1, in2}, "", "session-02.jsonl: email 1, user 1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			err := run(tt.args, &buf)
			if (tt.wantErr == "") != (err == nil) || (err != nil && !strings.Contains(err.Error(), tt.wantErr)) {
				t.Fatalf("run error = %v, want %q", err, tt.wantErr)
			}
			if !strings.Contains(buf.String(), tt.wantOut) {
				t.Errorf("output %q does not contain %q", buf.String(), tt.wantOut)
			}
		})
	}

	// After scrubbing, the copies pass -check and hold no personal text.
	if err := run([]string{"-out", out, in1, in2}, &bytes.Buffer{}); err != nil {
		t.Fatalf("scrub: %v", err)
	}
	outs := []string{filepath.Join(out, "session-01.jsonl"), filepath.Join(out, "session-02.jsonl")}
	if err := run(append([]string{"-check"}, outs...), &bytes.Buffer{}); err != nil {
		t.Errorf("check on scrubbed copies: %v", err)
	}
	for _, f := range outs {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatalf("read %s: %v", f, err)
		}
		if s := string(b); strings.Contains(s, "jdoe") || strings.Contains(s, "example.com") {
			t.Errorf("%s still has personal text: %s", f, s)
		}
	}
}
