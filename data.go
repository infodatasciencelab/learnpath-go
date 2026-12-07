// Package learnpath embeds the data files the service needs, so the binary
// runs from any folder. It sits at the repo root because go:embed only reaches
// files in its own folder or below, and skills.json is the starter's file,
// kept unchanged at the root.
package learnpath

import (
	"embed"
	"fmt"

	"github.com/infodatasciencelab/learnpath-go/internal/eval"
	"github.com/infodatasciencelab/learnpath-go/internal/roles"
	"github.com/infodatasciencelab/learnpath-go/internal/skills"
)

// files is read-only: embed.FS has no methods that change it.
//
//go:embed skills.json data/roles.json data/eval_cases.json
var files embed.FS

// Data is everything loaded from the embedded files.
type Data struct {
	Graph *skills.Graph
	Roles []roles.Role
	Cases []eval.Case
}

// Load parses and validates the embedded skill graph, roles and eval cases.
func Load() (Data, error) {
	raw, err := files.ReadFile("skills.json")
	if err != nil {
		return Data{}, fmt.Errorf("read skills.json: %w", err)
	}
	g, err := skills.Parse(raw)
	if err != nil {
		return Data{}, fmt.Errorf("skills.json: %w", err)
	}

	raw, err = files.ReadFile("data/roles.json")
	if err != nil {
		return Data{}, fmt.Errorf("read roles.json: %w", err)
	}
	rs, err := roles.Parse(raw, g)
	if err != nil {
		return Data{}, fmt.Errorf("roles.json: %w", err)
	}

	raw, err = files.ReadFile("data/eval_cases.json")
	if err != nil {
		return Data{}, fmt.Errorf("read eval_cases.json: %w", err)
	}
	cs, err := eval.ParseCases(raw, g)
	if err != nil {
		return Data{}, fmt.Errorf("eval_cases.json: %w", err)
	}

	return Data{Graph: g, Roles: rs, Cases: cs}, nil
}
