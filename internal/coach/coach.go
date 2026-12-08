// Package coach writes advice for one step of a learning path: an analogy to
// the skill the user knows best, exactly two pitfalls and a first exercise.
// The model writes it through one tool; any problem gives a deterministic
// fallback text instead, and every result says which one answered.
package coach

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/infodatasciencelab/learnpath-go/internal/llm"
	"github.com/infodatasciencelab/learnpath-go/internal/skills"
)

// Sources of a result.
const (
	SourceLLM      = "llm"
	SourceFallback = "fallback"
)

// Limits, stated in the prompt and checked on every answer (in characters).
const (
	MaxAnalogyLen  = 300
	MaxPitfallLen  = 200
	MaxExerciseLen = 300
	// maxTurns allows one answer, plus one more after an invalid answer was
	// sent back with its problems.
	maxTurns  = 2
	maxTokens = 4096 // thinking counts toward it
)

// Strength is the skill the user knows best. Name is "" when the profile is
// empty.
type Strength struct {
	Name  string
	Level int
	Years int
}

// Input describes the step to coach.
type Input struct {
	Skill     string // the step's skill
	Parent    string // its parent in the graph; "" for a root skill
	From      int    // the user's level now (0 = none)
	Target    int    // the step's target level
	Goal      string // the user's goal, in words
	Strongest Strength
}

// Advice is the coaching for one step.
type Advice struct {
	Analogy  string
	Pitfalls [2]string
	Exercise string
}

// Result is the advice, who wrote it and, for the fallback, why the model's
// answer was not used. Turns counts the model calls made.
type Result struct {
	Source string
	Advice Advice
	Note   string
	Turns  int
}

// Coach writes advice. A nil Advisor means the model is off.
type Coach struct {
	adv llm.Advisor
}

// New returns a Coach. Pass the Advisor already wrapped in an llm.Guard.
func New(adv llm.Advisor) *Coach {
	return &Coach{adv: adv}
}

const systemPrompt = `You coach a developer through one step of their learning path. Teach the new skill through what they already know.

Call submit_coaching exactly once, with three fields, in plain text without Markdown. Keep each field well under its hard limit; a longer field is rejected.
- analogy: one or two sentences comparing the new skill with the developer's strongest skill, naming that skill. Aim for about 200 characters; the hard limit is 300.
- pitfalls: exactly two different mistakes a developer with that background is likely to make with the new skill. One sentence each, about 120 characters; the hard limit is 200.
- first_exercise: one concrete exercise they can start today, sized to the step's target level. About 200 characters; the hard limit is 300.

Do not ask questions; the developer cannot answer.`

func tools() []llm.Tool {
	return []llm.Tool{{
		Name:        "submit_coaching",
		Description: "Submit the coaching for this step. Call this once.",
		Properties: map[string]any{
			"analogy":        map[string]any{"type": "string", "description": "At most 300 characters; names the strongest skill."},
			"pitfalls":       map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "minItems": 2, "maxItems": 2, "description": "Exactly two, each at most 200 characters."},
			"first_exercise": map[string]any{"type": "string", "description": "At most 300 characters."},
		},
		Required: []string{"analogy", "pitfalls", "first_exercise"},
	}}
}

// Advise returns advice for the step. It never fails: any problem with the
// model gives the fallback, with Note saying why.
func (c *Coach) Advise(ctx context.Context, in Input) Result {
	if c.adv == nil {
		return Result{Source: SourceFallback, Advice: Fallback(in), Note: "the model is off"}
	}
	adv, turns, err := c.run(ctx, in)
	if err != nil {
		return Result{Source: SourceFallback, Advice: Fallback(in), Note: err.Error(), Turns: turns}
	}
	return Result{Source: SourceLLM, Advice: adv, Turns: turns}
}

func describe(in Input) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Step: learn %s", in.Skill)
	if in.Parent != "" {
		fmt.Fprintf(&b, " (part of %s)", in.Parent)
	}
	fmt.Fprintf(&b, ", from level %d (%s) to level %d (%s), on a scale of 1 aware, 2 basic, 3 working, 4 advanced, 5 expert.\n",
		in.From, levelName(in.From), in.Target, levelName(in.Target))
	fmt.Fprintf(&b, "Goal: %s.\n", in.Goal)
	if s := in.Strongest; s.Name != "" {
		fmt.Fprintf(&b, "Strongest skill: %s, level %d (%s)", s.Name, s.Level, levelName(s.Level))
		if s.Years > 0 {
			fmt.Fprintf(&b, ", %d years", s.Years)
		}
		b.WriteString(".")
	} else {
		b.WriteString("Strongest skill: none listed yet; compare with general programming experience instead of naming a skill.")
	}
	return b.String()
}

func levelName(l int) string {
	if l == 0 {
		return "none"
	}
	return skills.LevelName(l)
}

// run asks the model, sends an invalid answer back once, and returns the
// advice with the number of model calls made. Errors mean "fall back".
func (c *Coach) run(ctx context.Context, in Input) (Advice, int, error) {
	req := llm.Request{
		System:    systemPrompt,
		Tools:     tools(),
		MaxTokens: maxTokens,
		Messages:  []llm.Message{{Role: llm.RoleUser, Content: []llm.Block{{Type: llm.BlockText, Text: describe(in)}}}},
	}
	for turn := 1; turn <= maxTurns; turn++ {
		resp, err := c.adv.Complete(ctx, req)
		if err != nil {
			return Advice{}, turn, err
		}
		// The response goes back as it came, thinking blocks included.
		req.Messages = append(req.Messages, llm.Message{Role: llm.RoleAssistant, Content: resp.Content})
		if resp.StopReason != llm.StopToolUse {
			return Advice{}, turn, fmt.Errorf("the model stopped without submitting coaching")
		}
		var results []llm.Block
		for _, b := range resp.Content {
			if b.Type != llm.BlockToolUse {
				continue
			}
			if b.Name != "submit_coaching" {
				results = append(results, llm.Block{Type: llm.BlockToolResult, ToolUseID: b.ID, IsError: true,
					Content: fmt.Sprintf("unknown tool %q; the only tool is submit_coaching", b.Name)})
				continue
			}
			adv, problems := Check(b.Input, in.Strongest.Name)
			if len(problems) == 0 {
				return adv, turn, nil
			}
			if turn == maxTurns {
				return Advice{}, turn, fmt.Errorf("the coaching was invalid twice: %s", strings.Join(problems, "; "))
			}
			results = append(results, llm.Block{Type: llm.BlockToolResult, ToolUseID: b.ID, IsError: true,
				Content: "The coaching was rejected. Fix these problems and call submit_coaching again:\n- " + strings.Join(problems, "\n- ")})
		}
		if len(results) == 0 {
			return Advice{}, turn, fmt.Errorf("the model asked for tools but sent no tool call")
		}
		req.Messages = append(req.Messages, llm.Message{Role: llm.RoleUser, Content: results})
	}
	return Advice{}, maxTurns, fmt.Errorf("no valid coaching after %d turns", maxTurns)
}

// Check validates a submit_coaching input field by field. strongest is the
// skill the analogy must name ("" when the user has none). It returns the
// advice, trimmed, or every problem found.
func Check(input json.RawMessage, strongest string) (Advice, []string) {
	var in struct {
		Analogy  *string  `json:"analogy"`
		Pitfalls []string `json:"pitfalls"`
		Exercise *string  `json:"first_exercise"`
	}
	dec := json.NewDecoder(bytes.NewReader(input))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		return Advice{}, []string{`input is not {"analogy", "pitfalls", "first_exercise"}: ` + err.Error()}
	}
	var problems []string
	text := func(field string, v *string, max int) string {
		if v == nil {
			problems = append(problems, field+" is missing")
			return ""
		}
		s := strings.TrimSpace(*v)
		switch n := utf8.RuneCountInString(s); {
		case n == 0:
			problems = append(problems, fmt.Sprintf("%s must be 1 to %d characters, not 0", field, max))
		case n > max:
			problems = append(problems, fmt.Sprintf("%s must be 1 to %d characters, not %d: rewrite it at about two thirds of the limit", field, max, n))
		}
		return s
	}
	var adv Advice
	adv.Analogy = text("analogy", in.Analogy, MaxAnalogyLen)
	if strongest != "" && adv.Analogy != "" && !strings.Contains(strings.ToLower(adv.Analogy), strings.ToLower(strongest)) {
		problems = append(problems, fmt.Sprintf("analogy must name the strongest skill, %q", strongest))
	}
	if len(in.Pitfalls) != 2 {
		problems = append(problems, fmt.Sprintf("pitfalls must have exactly 2 items, not %d", len(in.Pitfalls)))
	} else {
		for i, p := range in.Pitfalls {
			adv.Pitfalls[i] = text(fmt.Sprintf("pitfalls[%d]", i), &p, MaxPitfallLen)
		}
		if adv.Pitfalls[0] != "" && strings.EqualFold(adv.Pitfalls[0], adv.Pitfalls[1]) {
			problems = append(problems, "the two pitfalls must be different")
		}
	}
	adv.Exercise = text("first_exercise", in.Exercise, MaxExerciseLen)
	if len(problems) > 0 {
		return Advice{}, problems
	}
	return adv, nil
}

// Fallback is the deterministic advice used when the model is off or fails.
// It fits the same limits as the model's advice.
func Fallback(in Input) Advice {
	var adv Advice
	if s := in.Strongest.Name; s != "" {
		adv.Analogy = fmt.Sprintf("Learn %s the way you learned %s: start from the problem it solves, then compare each new idea with how %s handles the same problem.", in.Skill, s, s)
		adv.Pitfalls = [2]string{
			fmt.Sprintf("Assuming %s works like %s: check the idioms where they differ before reusing old habits.", in.Skill, s),
			fmt.Sprintf("Reading about %s without building with it: it sticks when you write and run real code.", in.Skill),
		}
	} else {
		adv.Analogy = fmt.Sprintf("Start from the problem %s solves, and relate each new idea to something you have already built.", in.Skill)
		adv.Pitfalls = [2]string{
			fmt.Sprintf("Jumping to advanced %s features before a small example works end to end.", in.Skill),
			fmt.Sprintf("Reading about %s without building with it: it sticks when you write and run real code.", in.Skill),
		}
	}
	adv.Exercise = fmt.Sprintf("Build the smallest thing that uses %s at level %d (%s): one feature, end to end, then explain in your own words how it works.",
		in.Skill, in.Target, levelName(in.Target))
	return adv
}
