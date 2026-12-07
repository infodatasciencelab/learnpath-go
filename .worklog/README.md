# Work log

Record the decisions that shaped your solution, and why you made them. Pick real choices you had to weigh, not every small step. Judges and reviewers read this alongside your code, demo and agent files.

Keep it short: a few lines per field is enough. Don't put your name or other personal details in this file.

## Linking decisions to your git history

Every decision must be traceable in your commits. Follow these three rules:

1. **Give each decision an ID**: `D1`, `D2`, `D3`, and so on, in the order you make them.
2. **Log it when you make it.** Add the entry to this file in the same commit as the first code that carries the decision out, or in an earlier commit. Don't write the log at the end.
3. **Tag every commit that carries the decision out** with a trailer on the last line of the commit message:

   ```
   Add retry wrapper for outbound HTTP calls

   Decision: D4
   ```

   A commit that carries out more than one decision gets one trailer line per decision.

Don't squash, rebase or force-push your history, because that removes the link between this log and your code.

Check your links before you submit:

```
git log --grep="Decision: D4" --oneline
git log --oneline -- .worklog/README.md
```

The first command should list the commits for that decision. The second should show this file growing over the five days, not appearing in one commit at the end.

## About your build

| | |
|---|---|
| Stack you built in | Go |
| Interface (API, CLI, UI, other) | JSON API plus server-rendered pages (`html/template`) |
| Coding agent(s) and model(s) | Claude Code, Claude Opus 5.5, with the official gopls-lsp plugin |
| LLM used in the agent feature | Claude Haiku 5.5 (`claude-haiku-5-5`) |
| Extensions built, if any | Planned, not built yet: dry-run preview of a goal change; Markdown export of a path |

## Decisions

Copy the block below once per decision.

### D1. Rebuild in a new repo from a written case study, instead of continuing the prototype

- **When:** day 4
- **Area:** agent setup, process
- **Context:** a first prototype, built after kick-off, worked, but its git history, session logs and decision trail had problems. I wrote them up in a case study with Claude in a separate chat, outside this build session (the case study is kept outside this repo), and had to choose how to continue.
- **Options considered:** keep working in the prototype repo; copy its code into a new repo; rebuild step by step from the case study, with the rules written first.
- **Choice:** rebuild step by step.
- **Why:** the prototype worked, but its history could not be fixed without rewriting it, its session logs were incomplete and outside git, and most design choices were taken in a planning session outside the build log, so the judges could not see who decided what. Rebuilding keeps the good design, puts every decision in this session, and starts with the rules that the prototype learned late (`CLAUDE.md`). Trade-off: we spend part of the time again on work that existed.
- **Agent's role:** read the case study, proposed `CLAUDE.md`; I added the decision rule, the folder boundaries, the Go version rule and the work log rules.
- **Commits:** `f5ad368`
- **Looking back:**

### D2. Format Go files after every agent edit with a hook written in Go

- **When:** day 4
- **Area:** agent setup, tooling
- **Context:** the agent writes most of the Go code, and every file must stay gofmt-clean. In the prototype, style problems were found only at review. This Windows PC has no jq and no make.
- **Options considered:** a bash one-liner in `settings.json` that parses the hook JSON with `sed`; a PowerShell hook using `ConvertFrom-Json`; a small Go program run by the hook.
- **Choice:** a Go program, `tools/gofmthook`, run by a Claude Code `PostToolUse` hook on `Edit|Write`.
- **Why:** it parses the hook JSON properly, works the same on Windows, macOS and Linux, and is tested like the rest of the code. The bash version parses JSON with a regex; the PowerShell version breaks on macOS and Linux. The hook always exits 0, so it can never block or undo an edit. It needed `go.mod` now: I set the `go` directive to 1.22, the lowest version our code will need (method patterns in `ServeMux`, per-iteration loop variables), so judges with an older Go can build it; dependencies may raise it later. Trade-off: about 50 lines of Go to maintain, and the first run after a change has to compile.
- **Agent's role:** I set the constraints: it must work on this Windows PC without jq or make, never fail on non-Go files, and never block or undo an edit. The agent proposed three options within them and recommended the Go program; I chose it for the reasons above and asked for the `go.mod` version choice to be recorded here. I also moved the agent's live check out of the hook's own folder, where a scratch file would have broken the hook's build.
- **Commits:** `fc05355`
- **Looking back:**

### D3. Run CI on GitHub Actions against the minimum and the latest Go

- **When:** day 4
- **Area:** testing, tooling
- **Context:** this PC has no C compiler, so `go test -race` can't run locally, and installing staticcheck was blocked. D2 also claims the code builds with the Go version in `go.mod`, and nothing checked that.
- **Options considered:** CI with the `go.mod` version only; CI with the latest stable Go only; both, as two jobs.
- **Choice:** one workflow on every push and pull request, with two jobs: the `go.mod` version (now 1.22) and stable. Both run `go vet` and `go test -race`; stable also runs gofmt and staticcheck v0.8.2. `GOTOOLCHAIN=local`, no API key, `LLM_MODE=off`.
- **Why:** the minimum job is the only proof of the claim in D2. I develop on Go 1.27, so I would not notice a feature the minimum version lacks; a judge would. `GOTOOLCHAIN=local` makes that job run on the `go.mod` version and fail, instead of quietly downloading a newer toolchain. The stable job matches what we develop with. staticcheck is pinned to v0.8.2, the version the prototype used with Go 1.27, so CI does not change under us. Adding CI before the first push means every later commit is checked while the code is still small. Trade-offs: about ten more lines and a minute of CI for the second job; if it fails for reasons outside our code, we drop it and log why. The module cache is off until there are dependencies.
- **Agent's role:** I asked for CI as its own commit, before the first push with Go code, running gofmt, vet, staticcheck and `go test -race` without an API key. The agent proposed the two-version matrix and the safeguards. I kept both jobs and asked for two changes: pin staticcheck to v0.8.2 instead of `@latest`, and set `GOTOOLCHAIN=local`.
- **Commits:** added in the next commit
- **Looking back:**

---

### Example

*Delete this example before you submit.*

### D1. Use one shared formatter config instead of editor defaults

- **When:** day 1
- **Area:** tooling
- **Context:** files written by the agent and by me were formatted differently, which made diffs noisy.
- **Options considered:** rely on editor defaults; add a formatter with a config file in the repo.
- **Choice:** a formatter with a config file, run before every commit.
- **Why:** clean diffs make the agent's changes easier to review. Trade-off: one extra setup step.
- **Agent's role:** I asked the agent to add the config and reformat the repo, then checked that only whitespace changed.
- **Commits:** `a1b2c3d`, `e4f5a6b`
- **Looking back:** same choice. I'd set it up before the first commit next time.

## Anything else

Optional: known limitations, shortcuts you took because of the five-day window, or what you'd build next.
