package eval_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/infodatasciencelab/learnpath-go/internal/eval"
)

func TestScore(t *testing.T) {
	explicit := eval.Case{Name: "e", Project: "p", Must: []string{"Docker", "Kubernetes"}, Allowed: []string{"Linux"}}
	implied := eval.Case{Name: "i", Project: "p", Implied: true, Must: []string{"Docker"}}

	tests := []struct {
		name     string
		returned map[string][]string
		want     []eval.CaseResult
		explicit eval.Metrics
		implied  eval.Metrics
		all      eval.Metrics
	}{
		{name: "perfect",
			returned: map[string][]string{"e": {"Kubernetes", "Docker"}, "i": {"Docker"}},
			want: []eval.CaseResult{
				{Name: "e", Returned: []string{"Docker", "Kubernetes"}, Missed: []string{}, Unwanted: []string{}, Recall: 1, Precision: 1},
				{Name: "i", Implied: true, Returned: []string{"Docker"}, Missed: []string{}, Unwanted: []string{}, Recall: 1, Precision: 1}},
			explicit: eval.Metrics{Cases: 1, Recall: 1, Precision: 1},
			implied:  eval.Metrics{Cases: 1, Recall: 1, Precision: 1},
			all:      eval.Metrics{Cases: 2, Recall: 1, Precision: 1}},
		{name: "allowed counts for precision, not recall; unknown counts against precision",
			returned: map[string][]string{"e": {"Docker", "Linux", "Java", "Java"}, "i": {}},
			want: []eval.CaseResult{
				{Name: "e", Returned: []string{"Docker", "Java", "Linux"}, Missed: []string{"Kubernetes"}, Unwanted: []string{"Java"},
					Recall: 0.5, Precision: 2.0 / 3},
				{Name: "i", Implied: true, Returned: []string{}, Missed: []string{"Docker"}, Unwanted: []string{}, Recall: 0, Precision: 0}},
			explicit: eval.Metrics{Cases: 1, Recall: 0.5, Precision: 2.0 / 3},
			implied:  eval.Metrics{Cases: 1},
			all:      eval.Metrics{Cases: 2, Recall: 0.25, Precision: 1.0 / 3}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := eval.Score([]eval.Case{explicit, implied}, func(c eval.Case) []string { return tt.returned[c.Name] })
			if !reflect.DeepEqual(r.Cases, tt.want) {
				t.Errorf("cases = %+v\nwant    %+v", r.Cases, tt.want)
			}
			if r.Explicit != tt.explicit || r.Implied != tt.implied || r.All != tt.all {
				t.Errorf("metrics = %+v / %+v / %+v, want %+v / %+v / %+v", r.Explicit, r.Implied, r.All, tt.explicit, tt.implied, tt.all)
			}
			if md := r.Markdown(); !strings.Contains(md, "| explicit | 1 |") || !strings.Contains(md, "| e | false |") {
				t.Errorf("Markdown() missing rows:\n%s", md)
			}
		})
	}
}
