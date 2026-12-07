package agent

import (
	"fmt"
	"slices"
	"strings"

	"github.com/infodatasciencelab/learnpath-go/internal/skills"
)

// FallbackLevel is the level the keyword fallback asks for: working
// knowledge, as it cannot judge depth from a mention.
const FallbackLevel = 3

// aliases maps other spellings and common abbreviations to skill names. Only
// spelling variants, never concepts ("iPhone" is not mapped to iOS): the
// fallback finds what the text names, and the eval shows what it misses.
func aliases() map[string][]string {
	return map[string][]string{
		"Golang":                   {"go"},
		"PostgreSQL":               {"postgres"},
		"React.js":                 {"react", "reactjs"},
		"Node.js":                  {"node", "nodejs"},
		"Next.js":                  {"nextjs"},
		"Vue.js":                   {"vue", "vuejs"},
		"Nest.js":                  {"nestjs"},
		"Kubernetes":               {"k8s"},
		"JavaScript":               {"js"},
		"TypeScript":               {"ts"},
		"AWS Lambda":               {"lambda"},
		"AWS S3":                   {"s3"},
		"Microsoft Power BI":       {"power bi"},
		"Google Cloud":             {"gcp"},
		"MSSQL":                    {"sql server"},
		"RAG":                      {"retrieval augmented generation", "retrieval-augmented generation"},
		"Machine Learning":         {"ml"},
		"C#":                       {"csharp"},
		".NET":                     {"dotnet"},
		"Tailwind":                 {"tailwindcss"},
		"Microsoft Power Platform": {"power platform"},
		"Automation Testing":       {"test automation"},
		"REST API":                 {"restful api", "rest apis"},
		"Spring Boot":              {"springboot"},
		"MongoDB":                  {"mongo"},
		"Microservices":            {"microservice"},
	}
}

// tokens lower-cases text and splits it into words. Letters, digits and the
// characters . + # - stay inside a word (node.js, c++, c#, .net); a dot at
// the end of a word is punctuation and is dropped. Hyphens split words.
func tokens(text string) []string {
	var out []string
	for _, f := range strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		isWord := r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '.' || r == '+' || r == '#'
		return !isWord
	}) {
		f = strings.TrimRight(f, ".")
		if f != "" {
			out = append(out, f)
		}
	}
	return out
}

// containsPhrase reports whether the words of phrase appear consecutively in
// words.
func containsPhrase(words, phrase []string) bool {
	if len(phrase) == 0 {
		return false
	}
	for i := 0; i+len(phrase) <= len(words); i++ {
		if slices.Equal(words[i:i+len(phrase)], phrase) {
			return true
		}
	}
	return false
}

// Keywords is the deterministic fallback: every skill whose name, or one of
// its aliases, appears as whole words in the project text, at FallbackLevel,
// sorted by skill id.
func Keywords(g *skills.Graph, project string) []Pick {
	words := tokens(project)
	al := aliases()
	var out []Pick
	for _, s := range g.All() {
		terms := append([]string{s.Name}, al[s.Name]...)
		for _, term := range terms {
			if containsPhrase(words, tokens(term)) {
				out = append(out, Pick{SkillID: s.ID, Level: FallbackLevel,
					Reason: fmt.Sprintf("the project text mentions %q", term)})
				break
			}
		}
	}
	return out
}
