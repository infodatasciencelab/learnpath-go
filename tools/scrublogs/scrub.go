package main

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"
)

// Placeholders written in place of what is removed.
const (
	phKey   = "<api-key>"
	phEmail = "<email>"
	phHome  = "~"
	phUser  = "<user>"
	phUUID  = "<uuid>"
	phID    = "<id>"
)

// rule is one kind of sensitive text and its placeholder.
type rule struct {
	name string
	re   *regexp.Regexp
	repl string
}

// Scrubber removes secrets and personal details from session logs. It is
// built per run (no package-level state): the user names it finds in the
// logs' working folders are added to the names it removes everywhere.
type Scrubber struct {
	rules     []rule
	homeRes   []*regexp.Regexp // capture group 1 is the user name
	email     *regexp.Regexp
	names     []string // user names to remove everywhere
	allowMail []string
}

// ignoredName reports profile folders that are not people.
func ignoredName(n string) bool {
	return slices.Contains([]string{"public", "default", "all users", "default user", "<user>"}, strings.ToLower(n))
}

// NewScrubber returns a Scrubber that also removes the given names. The
// patterns are constants, so compiling them cannot fail at run time.
func NewScrubber(names ...string) *Scrubber {
	s := &Scrubber{allowMail: []string{"noreply@anthropic.com"}}
	s.email = regexp.MustCompile(`[A-Za-z0-9._%+\-]+@[A-Za-z0-9\-]+(?:\.[A-Za-z0-9\-]+)*\.[A-Za-z]{2,}`)
	for _, n := range names {
		s.addName(n)
	}
	s.rules = []rule{
		// Secrets first, so nothing else rewrites part of a key.
		{"api-key", regexp.MustCompile(`sk-ant-[A-Za-z0-9_\-]{8,}`), phKey},
		{"api-key", regexp.MustCompile(`\bsk-[A-Za-z0-9_\-]{20,}`), phKey},
		{"api-key", regexp.MustCompile(`\bgh[pousr]_[A-Za-z0-9]{20,}`), phKey},
		{"api-key", regexp.MustCompile(`\bgithub_pat_[A-Za-z0-9_]{20,}`), phKey},
		{"api-key", regexp.MustCompile(`\bAKIA[0-9A-Z]{16}\b`), phKey},
		{"api-key", regexp.MustCompile(`(?i)\b(bearer\s+|x-api-key:?\s*|api[_-]?key["']?\s*[:=]\s*["']?)[A-Za-z0-9._\-]{20,}`), "${1}" + phKey},
		// Ids: UUIDs, and prefixed ids such as msg_, req_, toolu_, org_, acct_.
		{"uuid", regexp.MustCompile(`(?i)\b[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\b`), phUUID},
		{"id", regexp.MustCompile(`\b(msg|req|toolu|org|acct|user|sess|run|srvtoolu)_[A-Za-z0-9]{10,}\b`), phID},
	}
	// Home folders. In JSON a backslash is written twice, so allow 1 or 2.
	// Case-sensitive: "Users" and "home" as the systems write them, so that
	// routes such as /users/{id} are not taken for home folders.
	s.homeRes = []*regexp.Regexp{
		regexp.MustCompile(`\b[A-Za-z]:(?:\\\\|\\|/)Users(?:\\\\|\\|/)([^\\/"'\s:*?<>|]+)`),
		regexp.MustCompile(`(?:^|[\s"'=(])/(?:[a-z]/)?(?:Users|home)/([^/"'\s:]+)`),
	}
	return s
}

func (s *Scrubber) addName(n string) {
	n = strings.TrimSpace(n)
	if len(n) < 3 || ignoredName(n) {
		return
	}
	for _, have := range s.names {
		if strings.EqualFold(have, n) {
			return
		}
	}
	s.names = append(s.names, n)
}

// Counts says how many replacements each kind of rule made.
type Counts map[string]int

// Learn collects the user name from the home folder in each log line's
// top-level "cwd" field, the folder Claude Code ran in, so that it is removed
// everywhere, also outside a path. Free text is never read: it holds routes
// (/users/{id}) and example paths (C:\Users\NAME) that are not people. Lines
// that are not JSON teach nothing. Call it on every file before scrubbing any
// of them.
func (s *Scrubber) Learn(text string) {
	for line := range strings.Lines(text) {
		var entry struct {
			Cwd string `json:"cwd"`
		}
		if json.Unmarshal([]byte(line), &entry) != nil || entry.Cwd == "" {
			continue
		}
		for _, re := range s.homeRes {
			if m := re.FindStringSubmatch(entry.Cwd); m != nil {
				s.addName(m[1])
			}
		}
	}
}

// wordRe matches n as a whole word in any case: a name inside a longer word
// ("user" in "users" or "userID") is left alone.
func wordRe(n string) *regexp.Regexp {
	isWord := func(b byte) bool {
		return b == '_' || '0' <= b && b <= '9' || 'a' <= b && b <= 'z' || 'A' <= b && b <= 'Z'
	}
	expr := regexp.QuoteMeta(n)
	if isWord(n[0]) {
		expr = `\b` + expr
	}
	if isWord(n[len(n)-1]) {
		expr += `\b`
	}
	return regexp.MustCompile(`(?i)` + expr)
}

// Names returns the user names that will be removed.
func (s *Scrubber) Names() []string { return slices.Clone(s.names) }

// Scrub returns text with secrets, emails, home folders, user names and ids
// replaced by placeholders, and how many of each were replaced.
func (s *Scrubber) Scrub(text string) (string, Counts) {
	c := Counts{}
	for _, r := range s.rules {
		text = r.re.ReplaceAllStringFunc(text, func(m string) string {
			c[r.name]++
			return r.re.ReplaceAllString(m, r.repl)
		})
	}

	text = s.email.ReplaceAllStringFunc(text, func(m string) string {
		if slices.Contains(s.allowMail, strings.ToLower(m)) {
			return m
		}
		c["email"]++
		return phEmail
	})

	// Home folders become "~" (the path inside them is kept).
	for _, re := range s.homeRes {
		text = re.ReplaceAllStringFunc(text, func(m string) string {
			sub := re.FindStringSubmatchIndex(m)
			if sub == nil || ignoredName(m[sub[2]:sub[3]]) {
				return m
			}
			c["home"]++
			return m[:sub[0]+leadLen(m)] + phHome
		})
	}
	// Any other mention of a user name (project folders, prose, git output).
	for _, n := range s.names {
		text = wordRe(n).ReplaceAllStringFunc(text, func(string) string {
			c["user"]++
			return phUser
		})
	}
	return text, c
}

// leadLen is the length of a leading separator kept before a Unix home path
// (the regexp starts at a space, quote, = or parenthesis).
func leadLen(m string) int {
	if m != "" && strings.ContainsRune(" \t\n\"'=(", rune(m[0])) {
		return 1
	}
	return 0
}
