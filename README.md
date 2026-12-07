# learnpath-go

> **Draft** written during the unattended night run (see `docs/NIGHT-RUN.md`).
> To be reviewed. The live agent has not been tested yet.

A Go service that turns a developer's skills and goal into a learning path over
the Proxify skill graph (`skills.json`, 100 skills). Built for the Proxify
hackathon "Go beyond your stack" by a developer whose home stack is Python.

It covers the five capabilities of the challenge:

1. **Skill profile:** skills at levels 1-5 (1 aware … 5 expert), with years of
   experience per skill, and one goal: a **role**, a **new stack** or a
   **project**.
2. **Gap analysis:** the skills missing for the goal, with your level and the
   target. Ancestors in the graph are required at level 2. You can add or
   remove skills by hand; those changes are marked as manual, survive a goal
   change, and can be undone.
3. **Learning path:** one step per missing skill, from your level to the
   target, parents first, then the largest gap, then the skill id.
4. **Progress check:** mark steps done (your level rises to the target) and see
   the next step. After a goal change, rebuilding the path merges it: done
   steps stay done, steps no longer needed become obsolete, new ones are
   added, and a summary says what changed.
5. **Agent feature:** for a project goal, an agent (Claude Haiku 5.5 with three
   read-only tools over the graph) picks the skills the project needs, each
   with a level and a reason. If the model is off, fails, refuses or answers
   badly, a keyword search answers instead, and every answer says which one
   gave it (`source: "llm"` or `"fallback"`).

## Stack

| | |
|---|---|
| Language | Go 1.26 or newer (older toolchains from 1.21 download it automatically) |
| Interface | JSON API under `/api` plus server-rendered HTML pages (`html/template`, no JavaScript) |
| Storage | SQLite, one file, via `modernc.org/sqlite` (pure Go, no C compiler) |
| LLM | `claude-haiku-5-5` through the official `anthropic-sdk-go` |
| Dependencies | those two only, plus their own |

## Run it

```sh
go run ./cmd/learnpath                       # http://localhost:8080
go run ./cmd/learnpath -addr :9000 -db my.db # other port, other database file
```

The binary embeds its data, so it runs from any folder. The database file is
created on first start.

### The model: `LLM_MODE`

| `LLM_MODE` | What the agent does |
|---|---|
| `off` (default) | No model: the keyword fallback answers, with the note "the model is off". |
| `live` | Calls Claude Haiku 5.5. Needs `ANTHROPIC_API_KEY`; without it the server warns and uses the fallback. |
| `fail` | Every model call fails, so the fallback can be shown on purpose. |

Any other value stops the server at startup.

### What works without an API key

Everything: profile, gap, path, progress and the pages work without a model.
The agent answers with the keyword fallback, which finds the skills a project
description names (see the eval below for what it misses).

## Pages

Open `http://localhost:8080`, create a user, then use the links at the top:

- **Profile** (`/users/{id}`): add skills, set a goal (role, new stack or
  project); for a project, "Pick skills with the agent".
- **Gap** (`/users/{id}/gap`): missing skills and why (goal, ancestor or
  manual); remove a skill, add one, undo a manual change.
- **Path** (`/users/{id}/path`): "Update the path from the gap", progress, next
  step, "Mark done".

## API

Bodies are JSON. Errors are `{"error": "..."}` with 400 (bad input), 404 (no
such user, skill or step) or 409 (conflict). GET routes never write and never
call the model.

| Method and path | Body | What it does |
|---|---|---|
| `POST /api/users` | `{"name"}` | Create a user (201, `Location`). |
| `GET /api/users/{id}` | | Profile: skills, goal, picks. |
| `PUT /api/users/{id}/skills/{skillID}` | `{"level", "years"}` | Add or update a skill. |
| `DELETE /api/users/{id}/skills/{skillID}` | | Remove a skill. |
| `PUT /api/users/{id}/goal` | `{"kind": "role", "role_id"}` · `{"kind": "stack", "skill_id"}` · `{"kind": "project", "project"}` | Set the goal; clears earlier project picks. |
| `POST /api/users/{id}/goal/skills` | | Run the agent on the project goal and save its picks. |
| `GET /api/users/{id}/gap` | | The gap and every manual change. |
| `PUT /api/users/{id}/gap/manual/{skillID}` | `{"action": "add", "level"}` · `{"action": "remove"}` | Add or remove a skill by hand. |
| `DELETE /api/users/{id}/gap/manual/{skillID}` | | Undo a manual change. |
| `GET /api/users/{id}/path` | | The saved path, in order, with the next step. |
| `POST /api/users/{id}/path` | | Rebuild the path from the gap (merge) and summarise the changes. |
| `POST /api/users/{id}/path/steps/{skillID}/done` | | Complete a step; your level rises to its target. |

Roles: `backend-go`, `fullstack-ts`, `cloud-devops`, `ai-engineer`
(`data/roles.json`).

A short session (bash):

```sh
B=http://localhost:8080
curl -s -X POST $B/api/users -d '{"name":"Python dev"}'
curl -s -X PUT  $B/api/users/1/skills/75 -d '{"level":4,"years":8}'   # Python
curl -s -X PUT  $B/api/users/1/goal -d '{"kind":"role","role_id":"backend-go"}'
curl -s $B/api/users/1/gap
curl -s -X POST $B/api/users/1/path
curl -s -X POST $B/api/users/1/path/steps/52/done                    # Golang
```

## Eval

Twelve hand-labelled project descriptions (`data/eval_cases.json`). Each lists
the skills a good answer must contain and the ones that are acceptable. Four
of them, a third, describe the project without naming any technology
("implied"). Recall = must skills found / must skills; precision = returned
skills that are must or acceptable / returned skills; both are averaged per
case.

| Cases | Keyword fallback: recall | precision | Agent (live): recall | precision |
|---|---|---|---|---|
| explicit (8) | 0.97 | 0.97 | not run yet | |
| implied (4) | 0.00 | 0.00 | not run yet | |

The fallback finds what a description names and nothing it only implies;
that gap is what the agent is for. The fallback eval runs in CI
(`go test ./internal/agent -run TestFallbackEval -v` prints the table). The
live eval makes about 40-50 model calls and runs only on request:

```sh
LLM_MODE=live EVAL_LIVE=1 go test ./internal/agent -run TestLiveEval -v
```

## Tests and CI

```sh
gofmt -l .      # prints nothing
go vet ./...
go test ./...
```

Tests never call the live API: the agent loop is tested with scripted model
conversations, and the SDK adapter against a local HTTP server. Table-driven
cases stand alone. GitHub Actions runs `go vet` and `go test -race` on the Go
version in `go.mod` and on the latest stable Go, plus gofmt and staticcheck on
stable.

## Layout

| Path | What |
|---|---|
| `cmd/learnpath` | The server: flags, `LLM_MODE`, wiring. |
| `data.go`, `data/` | Embedded data: `skills.json` (the starter's file, unchanged), roles, eval cases. |
| `internal/skills`, `roles`, `profile` | The graph, the roles, the profile and goal types with their validation. |
| `internal/gap`, `roadmap` | Gap analysis; the path: order, merge, next step. |
| `internal/store` | SQLite storage. |
| `internal/llm` | `Advisor` interface, `Guard`, the SDK adapter; `llmtest` has the scripted fake. |
| `internal/agent` | The tool loop, its tools and the keyword fallback. |
| `internal/eval` | Eval cases and scoring. |
| `internal/web` | JSON API and pages. |
| `tools/gofmthook` | Claude Code hook: formats every edited Go file. |
| `tools/scrublogs` | Scrubs session logs before they are committed. |

## How it was built

With Claude Code (Claude Opus 5.5). The decisions, with who decided what, are
in `.worklog/README.md`; the rules the agent followed are in `CLAUDE.md`; the
spec is `docs/SPEC.md`.

## Known limits

- The live agent has not been run yet: the prompt and limits are untested
  against the real model.
- A skill that a new goal needs at a higher level, after its step was done, is
  reported but not added back to the path.
- No authentication: anyone who can reach the server can see and change every
  user. It is meant to run locally.
- Extensions (dry-run preview of a goal change, Markdown export) are not built.
