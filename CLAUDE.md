# CLAUDE.md — learnpath-go

A Go web service that builds learning paths from a skill graph, for the Proxify
hackathon "Go beyond your stack". The developer's home stack is Python: when a Go
idiom differs from the Python habit, say so in one sentence.

## Scope

Five core capabilities, all must work on screen: skill profile, gap analysis,
learning path, progress check, agent feature. Two planned extensions: dry-run
preview of a goal change (added/removed/kept, nothing saved) and Markdown export
of a path. Anything else needs the user's approval first. Capabilities,
milestones, open decisions and the time plan are in `docs/SPEC.md`.

## How we decide

When a choice is open (design, dependency, data format, API shape, anything that
belongs in the work log), propose 2-3 options with trade-offs and one
recommendation, then wait for the user's answer. Never decide alone. Record the
outcome as a `Dn` entry in the work log.

## Pace

From M1 on, the user works in accept-edits mode. Build a whole milestone
without stopping after each file, then stop and show: the check results
(`gofmt -l .`, `go vet ./...`, `go test ./...`), the curl calls tried and what
they returned, the staged file list and the proposed commit message. The user
still approves every commit, every push and every open decision: an open
decision stops the work even in the middle of a milestone.

## Folder boundaries

- Write, build and run git only inside this repo.
- `..\go-beyond-your-stack-starter-main\KIT-RIPARTENZA\`: read-only; only
  `CASO-STUDIO.md` may be read.
- `..\go-beyond-your-stack-starter-main\TEST\` (the prototype): read-only; only
  `data/roles.json` and `eval/cases.json` may be read. Never copy its code.
- Nothing else outside this repo may be read without asking.

## Stack and constraints

- Standard library first. Allowed dependencies: `modernc.org/sqlite`,
  `github.com/anthropics/anthropic-sdk-go`. Any other dependency needs approval
  and a work-log decision.
- `go.mod` keeps the `go` directive as low as the code and its dependencies
  allow, so judges with an older Go can build it. Our own code needs at least
  Go 1.22 (method and wildcard patterns in `ServeMux`, per-iteration loop
  variables). A dependency may require more: `go get` raises the directive, and
  the final value and its cause are recorded in the work log. No `toolchain`
  line. Don't use language or library features newer than the directive.
- No CGO (no C compiler on this PC). No make, no docker locally.
- Interface: JSON API plus `html/template` pages embedded with `embed`. No CLI,
  no JavaScript toolchain.
- Routing: `net/http.ServeMux` with method patterns (`GET /users/{id}`).
- Storage: SQLite, one file; tests use `:memory:`.

## Commands

    gofmt -l .            # must print nothing
    go vet ./...
    go test ./...
    go run ./cmd/learnpath

`go test -race` and `staticcheck` run in GitHub Actions only.

A `PostToolUse` hook (`.claude/settings.json` → `tools/gofmthook`) formats
every edited `.go` file. It never blocks an edit; a file with a syntax error
is left as written.

Change files only with the Edit and Write tools, never by rewriting them in
the shell (`sed`, heredocs, redirects): shell rewrites skip the gofmt hook,
depend on hand-typed line numbers, and can't be reviewed as a diff.

## Go style rules

- `gofmt` clean, `go vet` clean, before every commit.
- Never ignore an error. Wrap with `fmt.Errorf("...: %w", err)`. Form and
  path-value parsing errors (`strconv`) become 400 responses.
- **GET handlers never write and never call the LLM.** POST may do both,
  including coaching new steps automatically after a POST that changes the path.
- Package names must not shadow the standard library (`path`, `errors`, `log`,
  `sort`, `context`, `http`, `json`...). The learning path package is `roadmap`.
- `context.Context` is the first parameter of anything that does I/O.
- Define small interfaces where they are consumed; return concrete types.
- No package-level mutable state; wire dependencies in `main`.
- `log/slog` for logging. No `panic` outside `main` setup.
- Table-driven tests with `t.Run`. Test through exported APIs.
- Table-driven test cases must not depend on each other or on their order.
- Deterministic output: sort before returning; no map-order leaks.

## Domain rules

- Levels 1-5: 1 aware, 2 basic, 3 working, 4 advanced, 5 expert.
- `skills.json` has only `id`, `name`, `parent_id`. Gap = required skills for the
  goal plus their ancestors, ancestors required at level 2. Ancestors come in
  only for skills that stay in the gap: a removed skill leaves no foundation
  step behind, and an ancestor stays only if a remaining skill needs it.
- Goal kinds stay distinct: a role is everything around a job (the role's
  skills); a stack is getting to work in one technology (that skill at level 3);
  a project's skills are picked by the agent.
- Manual additions and removals in the gap belong to the user, not to the goal.
  They win over computed ones and survive both recomputation and a goal change;
  an explicit choice is never dropped silently. The gap marks every manual
  addition and removal as manual, and each one can be undone.
- Path order: topological (parent first), then largest missing level, then id.
- Path change = merge by skill: done steps stay done, unneeded steps become
  `obsolete`, new steps are added; the response summarises the changes.
- `skills.json` is the starter's file, unchanged. Never edit it.

## AI rules

- Model `claude-haiku-5-5` via the official Go SDK. No assistant prefill;
  `tool_choice` auto only. Thinking stays at the model's default; thinking
  blocks go back to the model unchanged and are never stored or logged.
- Every LLM call goes through one `Guard` around the `Advisor` interface:
  context deadline, low SDK retries (wall clock = timeout × (retries+1)),
  check `StopReason` (refusal, max_tokens) before reading content, validate
  every field including length limits, deterministic fallback on any failure.
  Responses carry `source: "llm"` or `"fallback"`.
- `LLM_MODE=live|off|fail` selects the real client, no LLM, or forced failure.
  Unset means live when `ANTHROPIC_API_KEY` is set, off when it is not.
- The agent's tools are read-only (`search_skills`, `skill_details`,
  `submit_skills`); the server validates the submission and returns errors to
  the model once.
- `go test` never calls the live API; tests use a fake `Advisor`.
- After fake tests pass for an AI feature, run one small live smoke test.
  Ask the user before any live run of more than about 50 calls.

## Secrets

- Never print, log, echo or store `ANTHROPIC_API_KEY` or any other secret.
  Don't dump the environment. Check presence only.
- No keys, tokens or `.env` in the repo, logs or database.

## Eval

- Hand-labelled cases; report recall and precision for agent vs fallback.
- At least one third of the cases describe the project without naming any
  technology.
- The fallback eval runs in CI; the live eval runs only on request.

## Git workflow

- Identity is repo-local (noreply address). Never change global git config.
- Small, focused commits: normally one per milestone (see Pace); propose a
  split when a milestone is large. Before committing, show the staged file
  list and the proposed message, and wait for the user's approval.
- Push only at the end of a milestone, when the user says so.
- Stage files by name; never `git add -A` or `git add .`.
- Never amend, rebase, squash or force-push.
- Line endings are LF everywhere (`.gitattributes`).
- Message: imperative subject ≤ 72 chars, optional body, then one final
  paragraph of trailers with no blank lines inside it:

      Add gap analysis for role goals

      Decision: D3
      Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>

  Check with `git log -1 --format=%(trailers)`.

## Work log (.worklog/README.md)

- No names or personal details, as the template asks.
- Each decision `Dn` is logged in the same commit as its first code, or earlier.
- Every commit that carries a decision out gets its `Decision: Dn` trailer.
- Fill "Agent's role" honestly: what was asked, where the user steered.
- Reuse of the prototype's design, `roles.json` and eval cases is declared
  under "Anything else".
- "Looking back" is written by the user, before the video is recorded. Claude
  may suggest questions to answer there, never the answers.

## Never in the repo

Personal notes, the restart kit, `*.db`, `.env`, binaries. Session logs are
exported to `agent-logs/` last, after the final code commit, scrubbed of local
paths, emails and account IDs (`go run ./tools/scrublogs -out agent-logs …`,
then `-check`), then checked with `git ls-files agent-logs` and
a search for the user's personal email (run locally, never written into a
committed file).
