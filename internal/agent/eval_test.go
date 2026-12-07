package agent_test

import (
	"context"
	"os"
	"testing"
	"time"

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

// TestLiveEval scores the agent against the real model. It is skipped unless
// LLM_MODE=live and EVAL_LIVE=1 are both set, and the API key is present;
// it makes about 3-4 calls per case (12 cases).
func TestLiveEval(t *testing.T) {
	if os.Getenv("LLM_MODE") != "live" || os.Getenv("EVAL_LIVE") != "1" {
		t.Skip("live eval: set LLM_MODE=live and EVAL_LIVE=1 to run it")
	}
	key := os.Getenv("ANTHROPIC_API_KEY")
	if key == "" {
		t.Skip("live eval: ANTHROPIC_API_KEY is not set")
	}
	d, err := learnpath.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	a := agent.New(llm.NewGuard(llm.NewAnthropic(key), 30*time.Second), d.Graph)
	fallbacks := 0
	r := eval.Score(d.Cases, picker(t, d.Graph, func(p string) []agent.Pick {
		res := a.Pick(context.Background(), p)
		if res.Source != agent.SourceLLM {
			fallbacks++
			t.Logf("fallback: %s", res.Note)
		}
		return res.Picks
	}))
	t.Logf("live eval (%d of %d cases fell back):\n%s", fallbacks, len(d.Cases), r.Markdown())
}
