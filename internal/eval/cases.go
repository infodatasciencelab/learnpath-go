// Package eval holds the hand-labelled project cases used to score how well
// skills are picked from a project description.
package eval

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/infodatasciencelab/learnpath-go/internal/skills"
)

// Case is one labelled project. Must lists the skills a good answer contains;
// Allowed lists skills that are acceptable but not required. Implied cases
// describe the project without naming any technology.
type Case struct {
	Name    string   `json:"name"`
	Project string   `json:"project"`
	Implied bool     `json:"implied"`
	Must    []string `json:"must"`
	Allowed []string `json:"allowed"`
}

// ParseCases decodes and validates the eval cases against the skill graph.
// Every skill must be spelled exactly as in skills.json, so that labels can be
// compared by name. Cases keep the order of the file.
func ParseCases(data []byte, g *skills.Graph) ([]Case, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var list []Case
	if err := dec.Decode(&list); err != nil {
		return nil, fmt.Errorf("decode eval cases: %w", err)
	}
	if len(list) == 0 {
		return nil, fmt.Errorf("decode eval cases: no cases")
	}

	names := make(map[string]bool, len(list))
	for _, c := range list {
		switch {
		case strings.TrimSpace(c.Name) == "":
			return nil, fmt.Errorf("eval case with project %q: empty name", c.Project)
		case names[c.Name]:
			return nil, fmt.Errorf("eval case %q: duplicate name", c.Name)
		case strings.TrimSpace(c.Project) == "":
			return nil, fmt.Errorf("eval case %q: empty project", c.Name)
		case len(c.Must) == 0:
			return nil, fmt.Errorf("eval case %q: no must skills", c.Name)
		}
		names[c.Name] = true
		if err := checkLabels(c, g); err != nil {
			return nil, err
		}
	}
	return list, nil
}

// checkLabels makes sure every label is a skill spelled as in the graph, and
// that no skill appears twice across Must and Allowed.
func checkLabels(c Case, g *skills.Graph) error {
	seen := make(map[string]string, len(c.Must)+len(c.Allowed))
	check := func(list, label string) error {
		s, ok := g.Lookup(label)
		switch {
		case !ok:
			return fmt.Errorf("eval case %q: %s skill %q does not exist", c.Name, list, label)
		case s.Name != label:
			return fmt.Errorf("eval case %q: %s skill %q is spelled %q in skills.json", c.Name, list, label, s.Name)
		}
		if prev, dup := seen[label]; dup {
			return fmt.Errorf("eval case %q: skill %q is in %s and %s", c.Name, label, prev, list)
		}
		seen[label] = list
		return nil
	}
	for _, label := range c.Must {
		if err := check("must", label); err != nil {
			return err
		}
	}
	for _, label := range c.Allowed {
		if err := check("allowed", label); err != nil {
			return err
		}
	}
	return nil
}
