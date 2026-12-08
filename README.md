# learnpath-go

A Go service that turns a developer's skills and goal into a learning path over
the Proxify skill graph (`skills.json`, 100 skills). Built for the Proxify
hackathon "Go beyond your stack" by a developer whose home stack is Python.

**Demo video:** https://www.youtube.com/watch?v=uBvsm1YVVc0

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
5. **Agent feature,** with Claude Haiku 5.5:
   - **Skill picker:** for a project goal, an agent with three read-only tools
     over the graph picks the skills the project needs, each with a level and
     a reason. If the model is off, fails, refuses or answers badly, a keyword
     search answers instead.
   - **Coach:** for a step still to do, an analogy to the skill you know best,
     exactly two pitfalls and a first exercise. If the model fails, a fixed
     text answers instead.

   Every answer says which one gave it (`source: "llm"` or `"fallback"`).

## Stack

| | |
|---|---|
| Language | Go 1.26 or newer (older toolchains from 1.21 download it automatically) |
| Interface | JSON API under `/api` plus server-rendered HTML pages (`html/template`, no JavaScript) |
| Storage | SQLite, one file, via `modernc.org/sqlite` (pure Go, no C compiler) |
| LLM | `claude-haiku-5-5` through the official `anthropic-sdk-go` |
| Dependencies | those two only, plus their own |

## Run it

The fastest way to try it:

```sh
go run ./cmd/learnpath -seed     # then open http://localhost:8080/users/1
```

`-seed` creates one demo user when the database has no users: a Python
developer (Python 4 with 8 years, SQL 3, Git 3, Docker 2) whose goal is the
backend-go role. On the path page, "Update the path from the gap" builds the
path, and "Coach me" coaches a step. On a database that already has users,
`-seed` adds nothing.

```sh
go run ./cmd/learnpath                       # http://localhost:8080
go run ./cmd/learnpath -addr :9000 -db my.db # other port, other database file
```

The binary embeds its data, so it runs from any folder. The database file is
created on first start.

### The model: `LLM_MODE`

| `LLM_MODE` | What the skill picker and the coach do |
|---|---|
| unset (default) | `live` if `ANTHROPIC_API_KEY` is set, `off` if not. |
| `live` | Calls Claude Haiku 5.5. Needs `ANTHROPIC_API_KEY`; without it the server warns and uses the fallback. |
| `off` | No model, even with a key: the keyword fallback answers, with the note "the model is off". |
| `fail` | Every model call fails, so the fallback can be shown on purpose. |

So setting the key is enough to use the agent. Any other value stops the
server at startup. The startup log line shows the mode in use (`llm_mode=`,
with `off-no-key` when off for lack of a key); the key itself is never logged.

Every page shows the same mode in a badge at the right of the nav: "AI: live"
(green), "AI: off" (grey), "AI: off (no API key)" (grey) or "AI: fail
(simulated failure)" (amber). It is the mode the server started with, not a
health check: rendering a page never calls the model.

### What works without an API key

Everything: profile, gap, path, progress and the pages work without a model.
The skill picker answers with the keyword fallback, which finds the skills a
project description names (see the eval below for what it misses), and the
coach with a fixed text built from the step and your strongest skill.

### Show the fallback on purpose

```sh
LLM_MODE=fail go run ./cmd/learnpath
```

Every model call fails, even with a key set. "Pick skills with the agent" then
answers with `source: "fallback"` and the note `model call failed: forced
failure (LLM_MODE=fail)`, and "Coach me" shows the fixed text. With
`LLM_MODE=off` the note says the model is off.

On the pages, picked skills and coaching carry a tag for their source: "by
Claude" (green) for `llm`, "fallback, no AI" (amber) for `fallback`, whether
the model failed or is off. The words say it too, so the colour is never the
only signal.

## Pages

Open `http://localhost:8080`, create a user, then use the links at the top:

- **Profile** (`/users/{id}`): add skills, set a goal (role, new stack or
  project); for a project, "Pick skills with the agent".
- **Gap** (`/users/{id}/gap`): missing skills and why (goal, ancestor or
  manual); remove a skill, add one, undo a manual change.
- **Path** (`/users/{id}/path`): "Update the path from the gap", progress, next
  step, "Mark done", and "Coach me" on each step still to do; the coaching
  shows under its step with its source. "Preview a goal change" shows what a
  new role or stack would do to the path, without saving it. "Export as
  Markdown" downloads the path (`GET /users/{id}/path.md`).

## Where the data lives and how to extend it

All three data files are embedded in the binary (`data.go`), so a change needs
a rebuild. They are validated at startup, and the server refuses to start on
any error.

- **Skills:** `skills.json` (the starter's file, never edited by this repo):
  id, name, parent. Ids must be positive and unique, names unique ignoring
  case, every parent must exist, and no parent chain may loop.
- **Roles:** `data/roles.json`. Each role has a slug and a list of skill ids,
  each with a minimum level. A role goal requires exactly those.
- **Stack goal:** no file. The chosen skill at level 3 (working).
- **Project goal:** the agent's picks (or the fallback's), stored per user in
  the database and cleared when the goal changes.
- **Ancestors:** taken from `parent_id` at the moment the gap is computed.
  Every ancestor of a required skill is required at level 2, unless the user
  removed that skill or the skill it leads to.
- **Coaching:** stored per user and step in the database, with the target
  level it was written for; the path shows it only while that target holds.
- **Eval cases:** `data/eval_cases.json`, referring to skills by name.

**Adding a skill** to `skills.json` with a new id just works after a rebuild.
It shows up in the skill lists, in the agent's search and in the keyword
fallback. Adding it to a role is one line in `roles.json`.

**Removing a skill** from `skills.json`:

- If a role or an eval case still names it, or another skill has it as parent,
  the server does not start and the error names the file and the skill. Fix
  those first.
- If only the database still refers to it (a profile skill, a stack goal,
  project picks, a manual change or a path step), the server starts, but those
  rows are orphaned. They show with an empty name. The removed skill no longer
  brings in its ancestors, so the ancestor steps it needed become obsolete when
  the path is rebuilt. Its rows cannot be deleted, undone or marked done: those
  routes check the skill id against the graph and answer 404. Changing the goal
  clears a stack goal or the picks; nothing clears the rest.
- Reusing a removed id for a different skill silently attaches the old rows to
  the new skill.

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
| `POST /api/users/{id}/goal/preview` | same as `PUT .../goal` | Dry run of a goal change: what the path would add, make obsolete and keep. Saves nothing, never calls the model (`"saved": false`). |
| `GET /api/users/{id}/gap` | | The gap and every manual change. |
| `PUT /api/users/{id}/gap/manual/{skillID}` | `{"action": "add", "level"}` · `{"action": "remove"}` | Add or remove a skill by hand. |
| `DELETE /api/users/{id}/gap/manual/{skillID}` | | Undo a manual change. |
| `GET /api/users/{id}/path` | | The saved path, in order, with the next step. |
| `POST /api/users/{id}/path` | | Rebuild the path from the gap (merge) and summarise the changes. |
| `POST /api/users/{id}/path/steps/{skillID}/done` | | Complete a step; your level rises to its target. |
| `POST /api/users/{id}/path/steps/{skillID}/coach` | | Coach a step still to do (409 otherwise): analogy, two pitfalls, first exercise, source. Stored; `GET .../path` shows it. |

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
curl -s -X POST $B/api/users/1/path/steps/52/coach                   # Golang
curl -s -X POST $B/api/users/1/path/steps/52/done
```

## Eval

Twelve hand-labelled project descriptions (`data/eval_cases.json`). Each lists
the skills a good answer must contain and the ones that are acceptable. Four
of them, a third, describe the project without naming any technology
("implied"). Recall = must skills found / must skills; precision = returned
skills that are must or acceptable / returned skills; both are averaged per
case.

Two live runs on day 5, one per prompt; the second prompt is the one the code
ships with. Recall / precision:

| Cases | Keyword fallback | Agent, run 1 (first prompt) | Agent, run 2 (shipped prompt) |
|---|---|---|---|
| explicit (8) | 0.97 / 0.97 | 1.00 / 1.00 | 0.97 / 0.94 |
| implied (4) | 0.00 / 0.00 | 1.00 / 1.00 | 1.00 / 0.82 |
| all (12) | 0.65 / 0.65 | 1.00 / 1.00 | 0.98 / 0.90 |

The model answered all 12 cases in both runs, in 2-5 turns and 3-11 seconds
per case. The fallback finds what a description names and nothing it only
implies; the agent closes that gap. The first prompt's only example ("run in
containers" implies Docker) leaked part of one implied case, so it was
revised once. The revision scored lower precision, with extra general picks
and a few stacks the description did not name. Each run is one sample on 12
cases, so small differences are noise. Details, per-case tables and every
pick: [`docs/eval/`](docs/eval/README.md).

The fallback eval runs in CI (`go test ./internal/agent -run TestFallbackEval
-v`). The live eval makes about 50 model calls and runs only on request;
`EVAL_MAX_CALLS` is a hard cap on API calls, retries included:

```sh
LLM_MODE=live EVAL_LIVE=1 EVAL_MAX_CALLS=60 go test ./internal/agent -run TestLiveEval -v
```

## Tests and CI

```sh
gofmt -l .      # prints nothing
go vet ./...
go test ./...
```

Tests never call the live API: the agent loop and the coach are tested with
scripted model conversations (including thinking blocks, which go back to the
model unchanged), and the SDK adapter against a local HTTP server. Table-driven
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
| `internal/agent` | The skill picker: tool loop, tools, keyword fallback. |
| `internal/coach` | The coach: one tool, field checks, fallback text. |
| `internal/eval` | Eval cases and scoring; the live reports are in `docs/eval/`. |
| `internal/web` | JSON API and pages. |
| `tools/gofmthook` | Claude Code hook: formats every edited Go file. |
| `tools/scrublogs` | Scrubs session logs before they are committed. |

## How it was built

With Claude Code (Claude Opus 5.5). The decisions, with who decided what, are
in `.worklog/README.md`; the rules the agent followed are in `CLAUDE.md`; the
spec is `docs/SPEC.md`.

## Known limits

- The eval has 12 cases and one run per prompt; the coach has been tried live
  on two steps only, and has no eval.
- The skill picker sometimes names a stack that the project description does
  not (for example React for a docs chatbot); that is why its precision is
  0.90 while its recall is 0.98.
- Stored coaching is not refreshed when the profile changes (a new strongest
  skill, for example) until "Coach again" is used on that step.
- Removing a skill from `skills.json` orphans the database rows that refer to
  it (see "Where the data lives").
- A skill that a new goal needs at a higher level, after its step was done, is
  reported but not added back to the path.
- No authentication: anyone who can reach the server can see and change every
  user. It is meant to run locally.

## Extras

- `-seed`: a demo user on an empty database (see "Run it").
- Dry-run preview of a goal change: `POST /api/users/{id}/goal/preview` and a
  form on the path page. It applies the goal to a copy of the profile, as
  setting it would: project picks are cleared, and manual gap changes stay.
  It then merges the new gap into the saved path in memory and returns the
  summary of changes. For a project goal it can show only the manual changes,
  because the picks come from the agent after the change.
- Markdown export of the path: `GET /users/{id}/path.md` (read-only, a
  download), linked from the path page. It contains the goal, the progress and
  next step, the steps in path order as a table, and each step's coaching with
  its source.
