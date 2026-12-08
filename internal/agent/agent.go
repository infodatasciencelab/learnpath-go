// Package agent picks the skills a project needs: a model with read-only
// tools over the skill graph, and a deterministic keyword fallback whenever
// the model is off or anything goes wrong. Every result says which one
// answered.
package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"slices"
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

// Limits on the loop and on a submission.
const (
	MaxTurns     = 8
	MaxPicks     = 12
	MaxReasonLen = 200  // characters
	maxTokens    = 4096 // thinking counts toward it, and 12 picks with reasons need ~1000

	maxResults = 15
)

// Pick is one skill the project needs, at Level, with a short reason.
type Pick struct {
	SkillID int
	Level   int
	Reason  string
}

// Result is the answer: the picks (sorted by skill id), who gave them, and,
// for the fallback, why the model's answer was not used. Turns counts the
// model calls made, including ones before a fallback (0 when the model is off).
type Result struct {
	Source string
	Picks  []Pick
	Note   string
	Turns  int
}

// Agent picks skills for a project. A nil Advisor means the model is off.
type Agent struct {
	adv   llm.Advisor
	graph *skills.Graph
}

// New returns an Agent. Pass the Advisor already wrapped in an llm.Guard.
func New(adv llm.Advisor, g *skills.Graph) *Agent {
	return &Agent{adv: adv, graph: g}
}

const systemPrompt = `You map a software project description to the skills a developer needs to build it, using a fixed skill graph.

Use search_skills to find skills (search by technology names and by concepts), and skill_details to check a skill and its parent. Then call submit_skills exactly once with 1 to 12 skills.

Include skills the description implies without naming them: think about what the project must do (for example, "users upload photos" implies file storage). Name a specific language, framework or vendor only when the description names it or when it is the de facto standard for what is described; otherwise prefer the general skill. Only submit skill ids that the tools returned. For each skill give the level needed: 1 aware, 2 basic, 3 working, 4 advanced, 5 expert. Give a reason of one short sentence (under 200 characters). Do not ask questions; the user cannot answer.`

func tools() []llm.Tool {
	return []llm.Tool{
		{
			Name:        "search_skills",
			Description: "Search the skill graph by a word or phrase (case-insensitive). Returns up to 15 skills with id, name and parent.",
			Properties:  map[string]any{"query": map[string]any{"type": "string", "description": "A technology, tool or concept, e.g. 'postgres' or 'containers'."}},
			Required:    []string{"query"},
		},
		{
			Name:        "skill_details",
			Description: "Show one skill: its name, parent, ancestors and children.",
			Properties:  map[string]any{"skill_id": map[string]any{"type": "integer"}},
			Required:    []string{"skill_id"},
		},
		{
			Name:        "submit_skills",
			Description: "Submit the final answer: 1 to 12 skills the project needs. Call this once.",
			Properties: map[string]any{"skills": map[string]any{
				"type": "array",
				"items": map[string]any{
					"type": "object",
					"properties": map[string]any{
						"skill_id": map[string]any{"type": "integer"},
						"level":    map[string]any{"type": "integer", "minimum": 1, "maximum": 5},
						"reason":   map[string]any{"type": "string"},
					},
					"required": []string{"skill_id", "level", "reason"},
				},
			}},
			Required: []string{"skills"},
		},
	}
}

// Pick returns the skills the project needs. It never fails: any problem
// with the model gives the keyword fallback, with Note saying why.
func (a *Agent) Pick(ctx context.Context, project string) Result {
	if a.adv == nil {
		return a.fallback(project, "the model is off (LLM_MODE=off)")
	}
	picks, turns, err := a.runLoop(ctx, project)
	if err != nil {
		res := a.fallback(project, err.Error())
		res.Turns = turns
		return res
	}
	return Result{Source: SourceLLM, Picks: picks, Turns: turns}
}

// fallback answers with the keyword search over the project text; note says
// why the model's answer was not used.
func (a *Agent) fallback(project, note string) Result {
	return Result{Source: SourceFallback, Picks: Keywords(a.graph, project), Note: note}
}

// runLoop runs the tool loop until a valid submission and returns the picks
// and the number of model calls made. Errors mean "fall back".
func (a *Agent) runLoop(ctx context.Context, project string) ([]Pick, int, error) {
	req := llm.Request{
		System:    systemPrompt,
		Tools:     tools(),
		MaxTokens: maxTokens,
		Messages: []llm.Message{{Role: llm.RoleUser, Content: []llm.Block{
			{Type: llm.BlockText, Text: "Project description:\n" + project},
		}}},
	}
	rejected := false // a submission was already sent back with errors once
	for turn := 1; turn <= MaxTurns; turn++ {
		resp, err := a.adv.Complete(ctx, req)
		if err != nil {
			return nil, turn, err
		}
		// The whole response goes back as it came, thinking blocks included:
		// the API rejects an edited history.
		req.Messages = append(req.Messages, llm.Message{Role: llm.RoleAssistant, Content: resp.Content})
		if resp.StopReason != llm.StopToolUse {
			return nil, turn, fmt.Errorf("the model stopped without submitting skills")
		}

		var results []llm.Block
		for _, b := range resp.Content {
			if b.Type != llm.BlockToolUse {
				continue
			}
			if b.Name == "submit_skills" {
				picks, problems := a.checkSubmission(b.Input)
				if len(problems) == 0 {
					return picks, turn, nil
				}
				if rejected {
					return nil, turn, fmt.Errorf("the submission was invalid twice: %s", strings.Join(problems, "; "))
				}
				rejected = true
				results = append(results, llm.Block{Type: llm.BlockToolResult, ToolUseID: b.ID, IsError: true,
					Content: "The submission was rejected. Fix these problems and call submit_skills again:\n- " + strings.Join(problems, "\n- ")})
				continue
			}
			out, err := a.runTool(b.Name, b.Input)
			res := llm.Block{Type: llm.BlockToolResult, ToolUseID: b.ID, Content: out}
			if err != nil {
				res.Content, res.IsError = err.Error(), true
			}
			results = append(results, res)
		}
		if len(results) == 0 {
			return nil, turn, fmt.Errorf("the model asked for tools but sent no tool call")
		}
		req.Messages = append(req.Messages, llm.Message{Role: llm.RoleUser, Content: results})
	}
	return nil, MaxTurns, fmt.Errorf("no valid submission after %d turns", MaxTurns)
}

// decodeStrict decodes JSON input into v, rejecting unknown fields.
func decodeStrict(input json.RawMessage, v any) error {
	dec := json.NewDecoder(bytes.NewReader(input))
	dec.DisallowUnknownFields()
	return dec.Decode(v)
}

// runTool runs a read-only tool and returns its JSON result.
func (a *Agent) runTool(name string, input json.RawMessage) (string, error) {
	var out any
	switch name {
	case "search_skills":
		var in struct {
			Query string `json:"query"`
		}
		if err := decodeStrict(input, &in); err != nil {
			return "", fmt.Errorf("invalid input for search_skills: %w", err)
		}
		q := strings.TrimSpace(in.Query)
		if q == "" || utf8.RuneCountInString(q) > 100 {
			return "", fmt.Errorf("query must be 1 to 100 characters")
		}
		out = a.search(q)
	case "skill_details":
		var in struct {
			SkillID int `json:"skill_id"`
		}
		if err := decodeStrict(input, &in); err != nil {
			return "", fmt.Errorf("invalid input for skill_details: %w", err)
		}
		d, ok := a.details(in.SkillID)
		if !ok {
			return "", fmt.Errorf("skill %d does not exist; use search_skills to find ids", in.SkillID)
		}
		out = d
	default:
		return "", fmt.Errorf("unknown tool %q; the tools are search_skills, skill_details and submit_skills", name)
	}
	b, err := json.Marshal(out)
	if err != nil {
		return "", fmt.Errorf("encode %s result: %w", name, err)
	}
	return string(b), nil
}

type skillRef struct {
	ID     int    `json:"id"`
	Name   string `json:"name"`
	Parent string `json:"parent,omitempty"`
}

func (a *Agent) ref(s skills.Skill) skillRef {
	r := skillRef{ID: s.ID, Name: s.Name}
	if p, ok := a.graph.Skill(s.ParentID); ok {
		r.Parent = p.Name
	}
	return r
}

// search finds skills whose name contains the query, or whose name or alias
// shares a word with it. Exact name matches come first, then by name.
func (a *Agent) search(query string) map[string]any {
	q := strings.ToLower(query)
	qWords := tokens(query)
	al := aliases()
	type hit struct {
		s     skills.Skill
		exact bool
	}
	var hits []hit
	for _, s := range a.graph.All() {
		name := strings.ToLower(s.Name)
		match := strings.Contains(name, q)
		for _, term := range append([]string{s.Name}, al[s.Name]...) {
			if match {
				break
			}
			for _, w := range tokens(term) {
				if slices.Contains(qWords, w) {
					match = true
					break
				}
			}
		}
		if match {
			hits = append(hits, hit{s, name == q || slices.Contains(al[s.Name], q)})
		}
	}
	slices.SortFunc(hits, func(x, y hit) int {
		if x.exact != y.exact {
			if x.exact {
				return -1
			}
			return 1
		}
		return strings.Compare(x.s.Name, y.s.Name)
	})
	out := []skillRef{}
	for i, h := range hits {
		if i == maxResults {
			break
		}
		out = append(out, a.ref(h.s))
	}
	res := map[string]any{"skills": out}
	if len(out) == 0 {
		res["hint"] = "No skill matches. Try a shorter word, a technology name, or a broader concept."
	}
	return res
}

type details struct {
	ID        int        `json:"id"`
	Name      string     `json:"name"`
	Parent    *skillRef  `json:"parent"`
	Ancestors []string   `json:"ancestors"`
	Children  []skillRef `json:"children"`
}

func (a *Agent) details(id int) (details, bool) {
	s, ok := a.graph.Skill(id)
	if !ok {
		return details{}, false
	}
	d := details{ID: s.ID, Name: s.Name, Ancestors: []string{}, Children: []skillRef{}}
	if p, ok := a.graph.Skill(s.ParentID); ok {
		r := a.ref(p)
		d.Parent = &r
	}
	for _, anc := range a.graph.Ancestors(id) {
		as, _ := a.graph.Skill(anc)
		d.Ancestors = append(d.Ancestors, as.Name)
	}
	for _, c := range a.graph.All() {
		if c.ParentID == id {
			d.Children = append(d.Children, a.ref(c))
		}
	}
	return d, true
}

// checkSubmission validates a submit_skills input. It returns the picks
// (sorted by skill id) or every problem found.
func (a *Agent) checkSubmission(input json.RawMessage) ([]Pick, []string) {
	var in struct {
		Skills []struct {
			SkillID int    `json:"skill_id"`
			Level   int    `json:"level"`
			Reason  string `json:"reason"`
		} `json:"skills"`
	}
	if err := decodeStrict(input, &in); err != nil {
		return nil, []string{"input is not {\"skills\": [{\"skill_id\", \"level\", \"reason\"}]}: " + err.Error()}
	}
	var problems []string
	if len(in.Skills) == 0 || len(in.Skills) > MaxPicks {
		problems = append(problems, fmt.Sprintf("submit 1 to %d skills, not %d", MaxPicks, len(in.Skills)))
	}
	seen := map[int]bool{}
	var picks []Pick
	for i, s := range in.Skills {
		reason := strings.TrimSpace(s.Reason)
		if _, ok := a.graph.Skill(s.SkillID); !ok {
			problems = append(problems, fmt.Sprintf("skills[%d]: skill_id %d does not exist", i, s.SkillID))
		}
		if seen[s.SkillID] {
			problems = append(problems, fmt.Sprintf("skills[%d]: skill_id %d is listed twice", i, s.SkillID))
		}
		seen[s.SkillID] = true
		if !skills.ValidLevel(s.Level) {
			problems = append(problems, fmt.Sprintf("skills[%d]: level %d is not between 1 and 5", i, s.Level))
		}
		if reason == "" || utf8.RuneCountInString(reason) > MaxReasonLen {
			problems = append(problems, fmt.Sprintf("skills[%d]: reason must be 1 to %d characters", i, MaxReasonLen))
		}
		picks = append(picks, Pick{SkillID: s.SkillID, Level: s.Level, Reason: reason})
	}
	if len(problems) > 0 {
		return nil, problems
	}
	slices.SortFunc(picks, func(x, y Pick) int { return x.SkillID - y.SkillID })
	return picks, nil
}
