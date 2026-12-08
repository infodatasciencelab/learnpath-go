package web

import (
	"fmt"
	"net/http"
	"strings"
)

// exportPath serves the saved path as a Markdown document. GET: it reads only.
func (s *Server) exportPath(w http.ResponseWriter, r *http.Request) {
	id, ok := s.pathInt(w, r, "id")
	if !ok {
		return
	}
	p, err := s.profiles.Profile(r.Context(), id)
	if s.storeFailed(w, err) {
		return
	}
	v, err := s.pathView(r.Context(), id)
	if s.storeFailed(w, err) {
		return
	}
	w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="learning-path-user-%d.md"`, id))
	if _, err := fmt.Fprint(w, pathMarkdown(p.Name, s.goalText(p.Goal), v)); err != nil {
		s.logger.Error("write export", "err", err)
	}
}

// cell makes text safe for one Markdown table cell.
func cell(s string) string {
	return strings.NewReplacer("|", `\|`, "\r", " ", "\n", " ").Replace(s)
}

// line keeps text on one line, for headings and list items.
func line(s string) string {
	return strings.NewReplacer("\r", " ", "\n", " ").Replace(s)
}

// pathMarkdown renders a path view, in path order, with each step's coaching.
func pathMarkdown(name, goal string, v pathJSON) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Learning path: %s\n\n", line(name))
	fmt.Fprintf(&b, "Goal: %s.\n\n", line(goal))
	if len(v.Steps) == 0 {
		b.WriteString("No path yet. Set a goal, then update the path.\n")
		return b.String()
	}
	fmt.Fprintf(&b, "Progress: %d done, %d to do.", v.Done, v.Todo)
	if n := v.Next; n != nil {
		fmt.Fprintf(&b, " Next: **%s**, from %s to %d (%s).", line(n.Name), n.FromName, n.Target, n.TargetName)
	}
	b.WriteString("\n\n| # | Skill | From | Target | Why | Status |\n|---|---|---|---|---|---|\n")
	for i, st := range v.Steps {
		fmt.Fprintf(&b, "| %d | %s | %s | %d · %s | %s | %s |\n",
			i+1, cell(st.Name), cell(st.FromName), st.Target, cell(st.TargetName), cell(st.Reason), cell(st.Status))
	}
	coached := false
	for _, st := range v.Steps {
		c := st.Coaching
		if c == nil {
			continue
		}
		if !coached {
			b.WriteString("\n## Coaching\n")
			coached = true
		}
		fmt.Fprintf(&b, "\n### %s (to %d · %s; source: %s)\n\n", line(st.Name), st.Target, st.TargetName, c.Source)
		fmt.Fprintf(&b, "**Analogy:** %s\n\n**Pitfalls:**\n\n- %s\n- %s\n\n**First exercise:** %s\n",
			line(c.Analogy), line(c.Pitfalls[0]), line(c.Pitfalls[1]), line(c.Exercise))
	}
	b.WriteString("\n_Exported by learnpath-go._\n")
	return b.String()
}
