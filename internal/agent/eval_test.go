package agent_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/anthropics/anthropic-sdk-go/option"

	learnpath "github.com/infodatasciencelab/learnpath-go"
	"github.com/infodatasciencelab/learnpath-go/internal/agent"
	"github.com/infodatasciencelab/learnpath-go/internal/eval"
	"github.com/infodatasciencelab/learnpath-go/internal/llm"
	"github.com/infodatasciencelab/learnpath-go/internal/skills"
)

func picker(t *testing.T, g *skills.Graph, pick func(project string) []agent.Pick) func(eval.Case) []string {
	return func(c eval.Case) []string { return names(t, g, pick(c.Project)) }
}

// TestFallbackEval scores the keyword fallback on the hand-labelled cases. It
// runs in CI. The floors guard against regressions; the implied cases are
// expected to score low, because the fallback only finds what is named.
func TestFallbackEval(t *testing.T) {
	d, err := learnpath.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	r := eval.Score(d.Cases, picker(t, d.Graph, func(p string) []agent.Pick { return agent.Keywords(d.Graph, p) }))
	t.Logf("fallback eval:\n%s", r.Markdown())

	if r.Explicit.Recall < 0.80 || r.Explicit.Precision < 0.90 {
		t.Errorf("explicit cases: recall %.2f, precision %.2f; want at least 0.80 and 0.90", r.Explicit.Recall, r.Explicit.Precision)
	}
	if r.Implied.Recall >= r.Explicit.Recall {
		t.Errorf("implied recall %.2f is not below explicit recall %.2f: the labels or the fallback changed", r.Implied.Recall, r.Explicit.Recall)
	}
}

// callBudget counts every HTTP request the SDK sends (retries included) and
// refuses to send more than max: the live eval can never overspend.
type callBudget struct {
	mu        sync.Mutex
	max, used int
}

func (b *callBudget) middleware(req *http.Request, next option.MiddlewareNext) (*http.Response, error) {
	b.mu.Lock()
	if b.used >= b.max {
		b.mu.Unlock()
		return nil, errors.New("eval call budget spent")
	}
	b.used++
	b.mu.Unlock()
	return next(req)
}

// liveRun is the agent's answer to one case, with what it cost.
type liveRun struct {
	res     agent.Result
	elapsed time.Duration
	calls   int
}

// TestLiveEval scores the agent against the real model, next to the keyword
// fallback. It is skipped unless LLM_MODE=live and EVAL_LIVE=1 are both set
// and the API key is present. EVAL_MAX_CALLS caps the API calls (default 60);
// cases after the cap fall back and are marked. EVAL_REPORT names a Markdown
// file to write the report to; EVAL_LABEL titles it.
func TestLiveEval(t *testing.T) {
	if os.Getenv("LLM_MODE") != "live" || os.Getenv("EVAL_LIVE") != "1" {
		t.Skip("live eval: set LLM_MODE=live and EVAL_LIVE=1 to run it")
	}
	key := os.Getenv("ANTHROPIC_API_KEY")
	if key == "" {
		t.Skip("live eval: ANTHROPIC_API_KEY is not set")
	}
	budget := &callBudget{max: 60}
	if v := os.Getenv("EVAL_MAX_CALLS"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			t.Fatalf("EVAL_MAX_CALLS=%q: want a positive number", v)
		}
		budget.max = n
	}
	d, err := learnpath.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	a := agent.New(llm.NewGuard(llm.NewAnthropic(key, option.WithMiddleware(budget.middleware)), 30*time.Second), d.Graph)

	runs := map[string]liveRun{}
	live := eval.Score(d.Cases, picker(t, d.Graph, func(p string) []agent.Pick {
		before, start := budget.used, time.Now()
		res := a.Pick(context.Background(), p)
		runs[p] = liveRun{res: res, elapsed: time.Since(start), calls: budget.used - before}
		return res.Picks
	}))
	fallback := eval.Score(d.Cases, picker(t, d.Graph, func(p string) []agent.Pick { return agent.Keywords(d.Graph, p) }))

	report := liveReport(os.Getenv("EVAL_LABEL"), d.Graph, d.Cases, live, fallback, runs, budget)
	t.Log("\n" + report)
	if path := os.Getenv("EVAL_REPORT"); path != "" {
		if err := os.WriteFile(path, []byte(report), 0o644); err != nil {
			t.Fatalf("write %s: %v", path, err)
		}
	}
}

func liveReport(label string, g *skills.Graph, cases []eval.Case, live, fb eval.Report, runs map[string]liveRun, budget *callBudget) string {
	var b strings.Builder
	if label == "" {
		label = "Live eval"
	}
	fmt.Fprintf(&b, "## %s\n\n", label)
	llmCases, turns := 0, 0
	var total time.Duration
	for _, r := range runs {
		if r.res.Source == agent.SourceLLM {
			llmCases++
		}
		turns += r.res.Turns
		total += r.elapsed
	}
	fmt.Fprintf(&b, "Model `%s`; %d of %d cases answered by the model, the rest by the fallback. "+
		"%d model turns, %d API calls (retries included; cap %d), %s in total.\n\n",
		llm.Model, llmCases, len(cases), turns, budget.used, budget.max, total.Round(100*time.Millisecond))

	b.WriteString("| Cases | n | Agent recall | Agent precision | Fallback recall | Fallback precision |\n|---|---|---|---|---|---|\n")
	for _, row := range []struct {
		name   string
		ag, fb eval.Metrics
	}{{"explicit", live.Explicit, fb.Explicit}, {"implied", live.Implied, fb.Implied}, {"all", live.All, fb.All}} {
		fmt.Fprintf(&b, "| %s | %d | %.2f | %.2f | %.2f | %.2f |\n", row.name, row.ag.Cases, row.ag.Recall, row.ag.Precision, row.fb.Recall, row.fb.Precision)
	}

	b.WriteString("\n| Case | Implied | Source | Turns | Time | Agent R / P | Fallback R / P | Agent missed | Agent unwanted |\n|---|---|---|---|---|---|---|---|---|\n")
	for i, c := range cases {
		r, ag, f := runs[c.Project], live.Cases[i], fb.Cases[i]
		source := r.res.Source
		if r.res.Note != "" {
			source += " (" + r.res.Note + ")"
		}
		fmt.Fprintf(&b, "| %s | %v | %s | %d | %.1f s | %.2f / %.2f | %.2f / %.2f | %s | %s |\n",
			c.Name, c.Implied, source, r.res.Turns, r.elapsed.Seconds(), ag.Recall, ag.Precision, f.Recall, f.Precision,
			strings.Join(ag.Missed, ", "), strings.Join(ag.Unwanted, ", "))
	}

	b.WriteString("\n| Case | Agent picks (level) |\n|---|---|\n")
	for _, c := range cases {
		var picks []string
		for _, p := range runs[c.Project].res.Picks {
			s, _ := g.Skill(p.SkillID)
			picks = append(picks, fmt.Sprintf("%s (%d)", s.Name, p.Level))
		}
		fmt.Fprintf(&b, "| %s | %s |\n", c.Name, strings.Join(picks, ", "))
	}
	return b.String()
}
