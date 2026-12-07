package eval_test

import (
	"strings"
	"testing"

	"github.com/infodatasciencelab/learnpath-go/internal/eval"
	"github.com/infodatasciencelab/learnpath-go/internal/skills"
)

func testGraph(t *testing.T) *skills.Graph {
	t.Helper()
	g, err := skills.Parse([]byte(`[
  {"id": 13, "name": "Docker", "parent_id": null},
  {"id": 88, "name": "Kubernetes", "parent_id": null},
  {"id": 204, "name": "Linux", "parent_id": null}
]`))
	if err != nil {
		t.Fatalf("skills.Parse: %v", err)
	}
	return g
}

func TestParseCases(t *testing.T) {
	data := `[
  {"name": "explicit", "project": "Docker on Kubernetes", "implied": false, "must": ["Docker", "Kubernetes"], "allowed": ["Linux"]},
  {"name": "implied", "project": "Run our services in containers", "implied": true, "must": ["Docker"], "allowed": []}
]`
	got, err := eval.ParseCases([]byte(data), testGraph(t))
	if err != nil {
		t.Fatalf("ParseCases: %v", err)
	}
	if len(got) != 2 || got[0].Implied || !got[1].Implied {
		t.Fatalf("ParseCases = %+v, want an explicit case then an implied one", got)
	}
}

func TestParseCasesErrors(t *testing.T) {
	oneCase := func(name, project, must, allowed string) string {
		return `[{"name": "` + name + `", "project": "` + project + `", "must": ` + must + `, "allowed": ` + allowed + `}]`
	}
	tests := []struct {
		name    string
		data    string
		wantErr string
	}{
		{"invalid JSON", `[{`, "decode eval cases"},
		{"no cases", `[]`, "no cases"},
		{"unknown field", `[{"name": "a", "project": "p", "implid": true, "must": ["Docker"]}]`, "unknown field"},
		{"empty name", oneCase(" ", "p", `["Docker"]`, `[]`), "empty name"},
		{"duplicate name", `[{"name": "a", "project": "p", "must": ["Docker"]}, {"name": "a", "project": "q", "must": ["Docker"]}]`, "duplicate name"},
		{"empty project", oneCase("a", " ", `["Docker"]`, `[]`), "empty project"},
		{"no must skills", oneCase("a", "p", `[]`, `["Docker"]`), "no must skills"},
		{"unknown must skill", oneCase("a", "p", `["Kafka"]`, `[]`), `must skill "Kafka" does not exist`},
		{"unknown allowed skill", oneCase("a", "p", `["Docker"]`, `["Kafka"]`), `allowed skill "Kafka" does not exist`},
		{"wrong spelling", oneCase("a", "p", `["docker"]`, `[]`), `is spelled "Docker"`},
		{"twice in must", oneCase("a", "p", `["Docker", "Docker"]`, `[]`), "is in must and must"},
		{"in must and allowed", oneCase("a", "p", `["Docker"]`, `["Docker"]`), "is in must and allowed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := eval.ParseCases([]byte(tt.data), testGraph(t))
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("ParseCases error = %v, want it to contain %q", err, tt.wantErr)
			}
		})
	}
}
