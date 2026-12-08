// Command scrublogs removes secrets and personal details from Claude Code
// session logs before they are committed: API keys and tokens, email
// addresses, home folders (C:\Users\NAME, /home/NAME, /c/Users/NAME), the
// user name of the folder each log ran in (its "cwd" field) and every -name,
// as whole words wherever else they appear, UUIDs and API ids.
//
//	go run ./tools/scrublogs -out agent-logs [-name EXTRA]... session1.jsonl ...
//	go run ./tools/scrublogs -check agent-logs/*.jsonl
//
// Outputs are named session-01.jsonl, session-02.jsonl... in argument order.
// With -check nothing is written: the files are scrubbed in memory and any
// replacement still found is reported, with exit status 1.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "scrublogs:", err)
		os.Exit(1)
	}
}

// names is a repeatable -name flag.
type names []string

func (n *names) String() string     { return strings.Join(*n, ",") }
func (n *names) Set(v string) error { *n = append(*n, v); return nil }

func run(args []string, out io.Writer) error {
	fs := flag.NewFlagSet("scrublogs", flag.ContinueOnError)
	fs.SetOutput(out)
	outDir := fs.String("out", "", "directory for the scrubbed copies")
	check := fs.Bool("check", false, "only report what would still be replaced; exit 1 if anything")
	var extra names
	fs.Var(&extra, "name", "another name to remove (repeatable)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	files := fs.Args()
	if len(files) == 0 {
		return errors.New("no input files")
	}
	if !*check && *outDir == "" {
		return errors.New("-out is required unless -check is set")
	}

	s := NewScrubber(extra...)
	contents := make([]string, len(files))
	for i, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			return fmt.Errorf("read %s: %w", f, err)
		}
		contents[i] = string(b)
		s.Learn(contents[i])
	}
	fmt.Fprintf(out, "names removed everywhere: %d\n", len(s.Names()))

	if *check {
		found := false
		for i, f := range files {
			_, c := s.Scrub(contents[i])
			if total(c) > 0 {
				found = true
				fmt.Fprintf(out, "%s: still contains %s\n", f, describe(c))
			}
		}
		if found {
			return errors.New("sensitive text found")
		}
		fmt.Fprintln(out, "clean")
		return nil
	}

	if err := os.MkdirAll(*outDir, 0o755); err != nil {
		return fmt.Errorf("create %s: %w", *outDir, err)
	}
	for i := range files {
		clean, c := s.Scrub(contents[i])
		name := filepath.Join(*outDir, fmt.Sprintf("session-%02d%s", i+1, filepath.Ext(files[i])))
		if err := os.WriteFile(name, []byte(clean), 0o644); err != nil {
			return fmt.Errorf("write %s: %w", name, err)
		}
		fmt.Fprintf(out, "%s: %s\n", name, describe(c))
	}
	return nil
}

func total(c Counts) int {
	n := 0
	for _, v := range c {
		n += v
	}
	return n
}

// describe lists the counts in a fixed order, e.g. "email 2, home 5".
func describe(c Counts) string {
	if total(c) == 0 {
		return "nothing replaced"
	}
	keys := make([]string, 0, len(c))
	for k := range c {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, fmt.Sprintf("%s %d", k, c[k]))
	}
	return strings.Join(parts, ", ")
}
