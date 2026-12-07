package eval

import (
	"fmt"
	"slices"
	"strings"
)

// CaseResult scores one case. Recall is must skills found / must skills.
// Precision is returned skills that are in must or allowed / returned skills;
// it is 0 when nothing was returned.
type CaseResult struct {
	Name      string
	Implied   bool
	Returned  []string // sorted
	Missed    []string // must skills not returned, sorted
	Unwanted  []string // returned skills in neither must nor allowed, sorted
	Recall    float64
	Precision float64
}

// Metrics are macro averages over a group of cases.
type Metrics struct {
	Cases     int
	Recall    float64
	Precision float64
}

// Report is the score of one picker over every case.
type Report struct {
	Cases    []CaseResult
	Explicit Metrics
	Implied  Metrics
	All      Metrics
}

// Score runs picked on every case (it returns skill names) and scores it.
func Score(cases []Case, picked func(Case) []string) Report {
	var r Report
	for _, c := range cases {
		r.Cases = append(r.Cases, scoreCase(c, picked(c)))
	}
	r.Explicit = average(r.Cases, func(c CaseResult) bool { return !c.Implied })
	r.Implied = average(r.Cases, func(c CaseResult) bool { return c.Implied })
	r.All = average(r.Cases, func(CaseResult) bool { return true })
	return r
}

func scoreCase(c Case, returned []string) CaseResult {
	got := slices.Clone(returned)
	slices.Sort(got)
	got = slices.Compact(got)
	res := CaseResult{Name: c.Name, Implied: c.Implied, Returned: got, Missed: []string{}, Unwanted: []string{}}

	found := 0
	for _, m := range c.Must {
		if slices.Contains(got, m) {
			found++
		} else {
			res.Missed = append(res.Missed, m)
		}
	}
	ok := 0
	for _, g := range got {
		if slices.Contains(c.Must, g) || slices.Contains(c.Allowed, g) {
			ok++
		} else {
			res.Unwanted = append(res.Unwanted, g)
		}
	}
	slices.Sort(res.Missed)
	res.Recall = float64(found) / float64(len(c.Must))
	if len(got) > 0 {
		res.Precision = float64(ok) / float64(len(got))
	}
	return res
}

func average(cases []CaseResult, keep func(CaseResult) bool) Metrics {
	var m Metrics
	for _, c := range cases {
		if keep(c) {
			m.Cases++
			m.Recall += c.Recall
			m.Precision += c.Precision
		}
	}
	if m.Cases > 0 {
		m.Recall /= float64(m.Cases)
		m.Precision /= float64(m.Cases)
	}
	return m
}

// Markdown renders the report as a summary table followed by one row per
// case.
func (r Report) Markdown() string {
	var b strings.Builder
	b.WriteString("| Cases | n | Recall | Precision |\n|---|---|---|---|\n")
	for _, row := range []struct {
		name string
		m    Metrics
	}{{"explicit", r.Explicit}, {"implied", r.Implied}, {"all", r.All}} {
		fmt.Fprintf(&b, "| %s | %d | %.2f | %.2f |\n", row.name, row.m.Cases, row.m.Recall, row.m.Precision)
	}
	b.WriteString("\n| Case | Implied | Recall | Precision | Missed | Unwanted |\n|---|---|---|---|---|---|\n")
	for _, c := range r.Cases {
		fmt.Fprintf(&b, "| %s | %v | %.2f | %.2f | %s | %s |\n", c.Name, c.Implied, c.Recall, c.Precision,
			strings.Join(c.Missed, ", "), strings.Join(c.Unwanted, ", "))
	}
	return b.String()
}
