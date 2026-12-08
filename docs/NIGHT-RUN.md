# Unattended runs

# Day 5 run

About two hours, unattended, on `night-run` (from `cb6ab9a`). Same rules as
the night run. Live API calls allowed, hard budget **110 model calls**.

## Summary

**Everything in scope is done; nothing is parked.** Every commit is pushed to
`night-run` with CI green; `main` is untouched. **102 of the 110 live calls
were used**, counted below. The key and the thinking text were never printed,
logged or stored.

**Read first: I changed data in your running server** (see "Incident" below).
A server was already listening on `localhost:8080`, and a README check of mine
sent requests to it. It created user 5 and changed user 1 ("Laura"): skills,
goal, path, and Golang marked done. I could not undo it safely. The cause, a
"listening" log line printed before the bind, is fixed in `44ad059`.

| Item | Commit | CI |
|---|---|---|
| 1 Live eval, agent vs fallback, two runs | `3fad77f` | green, run 48021543064 |
| 2 Coach (D17) | `48355b1` | green, run 48023301834 |
| Fix: log "listening" only after the bind | `44ad059` | green, run 48023639470 |
| 3 README final | `f4732a1` | green, run 48023684119 |
| 4a `-seed` demo user | `cf7bf68` | green, run 48023887991 |
| 4b Dry-run preview of a goal change | `e13aed8` | green, run 48024651231 |
| 4c Markdown export | `c892a90` | green, run 48025248045 |
| 4d Actions on Node.js 24 (checkout and setup-go v7) | `c1481d5` | green, run 48025342563; the Node.js 20 warning is gone |

**Live eval** (recall / precision; details in `docs/eval/`):

| Cases | Fallback | Run 1, first prompt | Run 2, shipped prompt |
|---|---|---|---|
| explicit (8) | 0.97 / 0.97 | 1.00 / 1.00 | 0.97 / 0.94 |
| implied (4) | 0.00 / 0.00 | 1.00 / 1.00 | 1.00 / 0.82 |
| all (12) | 0.65 / 0.65 | 1.00 / 1.00 | 0.98 / 0.90 |

The first prompt's only example leaked part of one implied case, so I used
the one revision. It scored *lower* precision, and I kept it anyway; both
runs are reported.

**Coach, live:** the first try fell back on both steps (analogies of 316 and
301 characters against a 300 limit). After asking for about two thirds of each
limit, Golang and Docker were each coached by the model in one turn.

**To confirm** (taken unattended):

- keeping the revised prompt;
- D17, the coach design (in the work log, 10 lines; the log is at 196 lines);
- the preview as a POST, with only role and stack on the page;
- the export at `/users/{id}/path.md`, beside the pages;
- the demo user's skills.

**Internal changes:** a new `step_coaching` table, and 5 new routes (coach, preview and export; none changed or removed). `web.New` takes a `Coacher`, and `Profiles` has `SetCoaching` and `Coaching`. `putGoal` and `setGoalForm` now share their parsing with the preview.

**Mistakes, besides the incident:** two wrong test expectations of mine: the CSS contains `status-obsolete`, and the error page escapes quotes. The code was right both times.

**Still yours:**
- review, then fast-forward `main`;
- confirm the items above;
- check user 1 in your local database;
- "Looking back" in the work log;
- export the session logs last (`tools/scrublogs`).

## Live API calls (budget 110)

Every HTTP request to the API counts, retries included. The eval counts them
with an SDK middleware that refuses to send past its cap.

| Step | Calls | Total |
|---|---|---|
| Live eval run 1 (original prompt, cap 55) | 46 | 46 |
| Live eval run 2 (revised prompt, cap 50) | 50 | 96 |
| Coach smoke test 1: Golang and Docker, 2 turns each, both fell back (analogy over 300 characters) | 4 | 100 |
| Coach smoke test 2 (prompt asks for two thirds of each limit): Golang, 1 turn, model | 1 | 101 |
| Coach smoke test 3: Docker, 1 turn, model; the path page shows it | 1 | 102 |

No more live calls after this point: 8 of the 110 are left unused.

## Scope and status

| # | Item | Status |
|---|---|---|
| 1 | Live eval, agent vs fallback; one prompt revision allowed | done (see log) |
| 2 | Coach (D17) | done (see log) |
| 3 | README final | done (see log) |
| 4a | `-seed` demo user | done (see log) |
| 4b | Dry-run preview of a goal change | done (see log) |
| 4c | Markdown export of the path | done (see log) |
| 4d | GitHub Actions versions | done (see log) |

## Decisions taken unattended (to be confirmed)

- **Prompt revision, and keeping it.** I revised the prompt because its only example of an implied skill ("run in containers" implies Docker) leaked part of one implied eval case, and the smoke test had shown the agent naming an unnamed stack. The revised prompt scored lower precision (0.90 vs 1.00), with the same recall. I kept it anyway, because it is the prompt without the leak and the README must report the prompt the code ships with. Both runs are reported in `docs/eval/`. The other way: revert to the original prompt, which would be a second prompt change, and then fix the leak by changing its example.
- **D17, the coach.** One todo step per POST, through a single `submit_coaching` tool, stored in a new `step_coaching` table tied to the target level, shown on the path page only while that target holds. The details are in the work log. When the analogy is checked against "the strongest skill", that skill is the user's highest level, then most years, then lowest id, leaving out the step's own skill.

## Parked

(none yet)

## Incident: I changed data in your running server

While checking the README's curl session (no API calls, key unset), I started
the server on `localhost:8080`. A server was already running there (an older
binary, probably yours from this morning), so mine failed to bind. My readiness
check waited for the "listening" log line, which `main` printed *before* the
bind, so the session's calls went to your server and its database (probably
`learnpath.db` in the repo folder, the default `-db`). They:

- created user 5, "Python_dev";
- on user 1 ("Laura"): set Python to level 4 with 8 years, set the goal to the
  role backend-go, rebuilt the path, and marked the Golang step done (Golang is
  now level 4);
- tried to coach Golang, which your older binary answered with 404.

I do not know the earlier values and there is no backup, so I did not try to
undo anything; I touched nothing more. Fixed forward: `main` now binds first
and logs "listening" only once the port is taken, and from then on my smoke
tests used free ports and checked that my own process was still running.

## Log

- **Live eval done:**
  - `TestLiveEval` now reports the agent next to the fallback, with source, turns and time per case, every pick with its level (from run 2 on), and the API calls used. An SDK middleware counts every request, retries included, and refuses to send past `EVAL_MAX_CALLS`. The report goes to `EVAL_REPORT`.
  - Run 1, original prompt: 1.00 recall / 1.00 precision on explicit, implied and all; 46 calls.
  - Run 2, revised prompt: explicit 0.97 / 0.94, implied 1.00 / 0.82, all 0.98 / 0.90; 50 calls, which was exactly its cap (no case was cut off).
  - The fallback: explicit 0.97 / 0.97, implied 0.00 / 0.00.
  - The summary and caveats are in `docs/eval/README.md`.
  - Commit `3fad77f`, CI run 48021543064 green; the trim commit `cb6ab9a` before it is green too (run 48020679126).
- **Coach done (D17):**
  - package `coach`: `Advise` (one tool, one retry with the problems listed), `Check` (field by field) and `Fallback`;
  - a `step_coaching` table with `SetCoaching` and `Coaching` in the store;
  - an API route and a page form; the path JSON and the page show each step's coaching with its source;
  - tests: 15 `Check` cases, 9 scripted conversations (including thinking and redacted_thinking sent back unchanged), the fallback checked against the limits for every skill, 5 store cases, 9 API cases, a scripted-model route test and a page test.
  - Checks: gofmt, vet and tests clean; 182 subtests of the changed packages pass when run alone.
  - Live: the first smoke test fell back on both steps (analogies of 316 and 301 characters, even after being told). Haiku does not count characters precisely, so the prompt now asks for about two thirds of each hard limit, and a rejection asks to rewrite at that size. After the change, Golang and Docker were each coached in one turn (5.7 s and 2.3 s).
  - Commit `48355b1`.
- **Bind fix:** commit `44ad059` (see the incident above).
- **README done:**
  - the draft banner is gone;
  - the skill picker and the coach are both described under capability 5;
  - new: how to show the fallback with `LLM_MODE=fail` (checked against the binary: both notes read `model call failed: forced failure (LLM_MODE=fail)`);
  - the coach route, the coach button, coaching storage, both eval runs with a link to `docs/eval/`, and updated known limits.
  - The curl session was rerun against my own server on a free port: all 2xx.
  - Commit `f4732a1`.
- **4a `-seed` done:**
  - `seed` in `main` creates "Demo: Python developer" (Python 4 with 8 years, SQL 3 with 5, Git 3 with 6, Docker 2 with 2) with the backend-go role goal, only when there are no users; skills are looked up by name;
  - 3 standalone test cases;
  - checked against the binary twice on a fresh database: the first start seeds, the second adds nothing;
  - README "Run it" and "Extras"; the work log's "Extensions built" row.
  - Commit `cf7bf68`.
- **4b preview done:**
  - `POST /api/users/{id}/goal/preview` takes the same body as `PUT .../goal`, plus a page form (role or stack) that renders the path page with a preview box;
  - it applies the goal to a copy of the profile, as `SetGoal` would (picks cleared, manual changes kept), and merges the gap into the saved path in memory;
  - a project goal gets a notice, because its picks come from the agent after the change and the preview never calls the model;
  - goal parsing is now shared by `PUT .../goal` and the preview (`decodeGoal`, `formGoal`); the routes are unchanged;
  - tests: 8 API cases, each checking that the profile and the path read the same before and after the call, and a page test. One page check was wrong in my test (the CSS contains `status-obsolete`), not in the code;
  - checked against the binary: the demo user's path keeps Docker and makes 5 steps obsolete in the preview, and the saved path is unchanged.
  - Decision taken unattended: POST (it needs a body), and the page offers role and stack only.
  - Commit `e13aed8`.
- **4c Markdown export done:**
  - `GET /users/{id}/path.md` serves `text/markdown` as a download (`learning-path-user-N.md`): the goal, the progress and next step, the steps in path order as a table (cells escaped), and each step's coaching with its source;
  - errors use the HTML error page, like the other pages; a link sits on the path page;
  - tests: 6 standalone cases and a link test. One expectation was wrong in my test (the error page escapes quotes), not in the code;
  - checked against the binary with the seeded demo user and one coached step.
  - Decision taken unattended: the route sits beside the pages (`/users/...`), not under `/api`, because it is a document for people, not JSON.
  - Commit `c892a90`.
- **4d Actions versions:**
  - the latest releases and their `action.yml`, checked through the GitHub API: checkout v7.0.1 (2026-07-20) and setup-go v7.1.0 (2026-11-17) run on node24; our v4 and v5 ran on node20, which triggers the deprecation warning. The `v7` major tags exist.
  - The release notes of v5-v7 were checked for breaking changes: checkout v7 blocks fork checkouts for `pull_request_target`, which we don't use; setup-go v6 changed toolchain handling, which matters only with a `toolchain` line in `go.mod`, and we have none.
  - Updated to `actions/checkout@v7` and `actions/setup-go@v7`.
  - Commit `c1481d5`, CI run 48025342563 green. The previous run (48025248045) had the annotation "Node.js 20 is deprecated … actions/checkout@v4, actions/setup-go@v5"; the new run has no annotations.
- All commits of this run were checked green through the GitHub API (see the summary).

---

# Night run — day 4 to day 5

## Summary (read this first)

**All five items are done; nothing is parked.** Five commits are on
`night-run`, one per item, each with local checks green: gofmt, vet, tests,
and every subtest run on its own (300 at the end). `main` is untouched at
`6985b31`. The live Anthropic API was never called.

| Item | Commit | CI |
|---|---|---|
| M4: path and progress (D11, D12) | `b162df8` | green, run 47917651425 |
| Pages for profile, gap and path (D13) | `26d3dd3` | green, run 47919224740 |
| Agent, offline (D14) | `d0f1d43` | green, run 47922113521 |
| Session-log scrubber (D15) | `8366b45` | green, run 47923560661 |
| README draft | the last commit on the branch | see the log below |

**To confirm in the morning** (all logged in `.worklog/README.md` as "taken
unattended, to be confirmed"):

- **D12, the path:**
  - an explicit `POST .../path` rebuild; GET never rebuilds;
  - a done step always stays done, and if a new goal needs that skill higher it is only reported (`done_still_missing`), not reopened;
  - completing a step raises the profile level.
- **D13, the pages:** routes under `/users/{id}`; POST-redirect-GET; "Update the path" renders the page directly to show the summary.
- **D14, the agent:**
  - picks are stored per user and cleared on any goal change;
  - `LLM_MODE` defaults to `off`;
  - the fallback uses spelling-only aliases, at level 3;
  - limits: 8 turns, 1-12 skills, reasons up to 200 characters, a 90-second cap per run.
- **D15, the scrubber:** it learns user names from home paths and over-scrubs on purpose.

**Signatures changed, internal only** (callers updated; no committed route was changed or removed):

- `web.New` now returns an error and takes a `SkillPicker`;
- `gap.Targets` takes the project picks;
- `store.SetGoal` also clears the picks.

**Still to do (not in tonight's scope, or needs you):**

1. **Test the agent live.** First a single smoke run: set a project goal, run `LLM_MODE=live go run ./cmd/learnpath`, then click "Pick skills with the agent". Then, with your approval, the live eval (about 40-50 calls): `LLM_MODE=live EVAL_LIVE=1 go test ./internal/agent -run TestLiveEval -v`. The prompt and the limits are untested against the real model.
2. Review, then fast-forward `main` to `night-run`.
3. Not built: the coach (M7) and the extensions (M8). `docs/SPEC.md` still lists the milestones in the old order; the night ran the pages before the agent, as instructed.
4. Before submission:
   - "Looking back" (yours);
   - delete the "Example" block in the work log;
   - export the session logs last, with `go run ./tools/scrublogs -out agent-logs …`, then `-check`.

**Mistakes made and fixed during the night,** so you can judge the review risk:

- Several test expectations were wrong, all caught by the tests themselves: I guessed skill ids instead of checking them, and got the order of tied path steps wrong. The code was right each time.
- The first version of `agent.fallback` ran the keyword search on the failure note instead of the project text. I caught it while reading the code, before any test ran.
- The first alias list contained a few concept mappings ("data pipelines", "prompting", "firestore") and the common word "rest". I removed them before the eval was run.

---

Unattended run on branch `night-run`, started from `main` at `6985b31` (M3, CI
green). `main` is not touched; the user fast-forwards it after review.

## Rules for this run

- One commit per milestone on `night-run`, pushed after each; usual checks
  (gofmt, vet, test, every subtest alone) and trailers. No approval needed
  tonight only.
- Never call the live Anthropic API. Never amend, rebase or rewrite. Nothing
  outside the repo, no secrets.
- Open decisions: take the recommended option, log it as "taken unattended,
  to be confirmed".
- Blocked: retry once, try another approach, simplify, then park here.

## Scope and status

| # | Item | Status |
|---|---|---|
| 1 | M4: path and progress | done (see log) |
| 2 | Pages for profile, gap and path | done (see log) |
| 3 | Agent, offline: Advisor, Guard, fallback, scripted tool loop, LLM_MODE, fallback eval | done offline; needs a live test by the user |
| 4 | Session-log scrubber tool | done; not run on the real logs (they are outside the repo) |
| 5 | README draft | done (marked as a draft at the top) |

## Decisions taken unattended (to be confirmed)

- **D12, path API and merge details.**
  - `GET /api/users/{id}/path` reads the saved path; `POST` on the same URL rebuilds it by merging the current gap, and returns a summary of the changes; `POST .../path/steps/{skillID}/done` marks a step done.
  - Completing a step raises the profile level to the step's target in the same transaction, and never lowers it.
  - A done step always stays done. If a new goal needs that skill higher, it is listed under `done_still_missing`, not reopened.
  - An obsolete step needed again comes back as todo, counted as `added`.
  - Completing an obsolete step returns 409.
- **D13, pages.**
  - Server-rendered, with no JavaScript: `/` lists and creates users; `/users/{id}` is the profile and goal page, `/users/{id}/gap` the gap, `/users/{id}/path` the path.
  - Each form POST redirects back to its page with a 303. "Update the path" renders the page directly, so the summary of changes shows.
  - Pages render the same views as the JSON API.
  - `web.New` now returns an error (parsing the templates can fail). Its only callers are `main` and the tests.
- **D14, the agent, offline.**
  - Picks are stored per user, with their source, and cleared on a goal change.
  - `POST /api/users/{id}/goal/skills` runs the agent; the profile page has a button for it.
  - `LLM_MODE` defaults to `off`; `live` without a key falls back with a warning; an unknown mode stops the server.
  - The fallback uses spelling-only aliases, at level 3.
  - Limits: 8 turns; 1-12 skills; reasons of at most 200 characters; Guard size limits; a 90-second cap on a whole run.
  - The live eval test is skipped unless `LLM_MODE=live` and `EVAL_LIVE=1` are set.
- **D15, the scrubber.**
  - It learns user names from home paths, so no real name is ever typed or committed.
  - Outputs are renamed `session-NN.jsonl`; `-check` re-scans the files and exits 1 if anything sensitive is still found.
  - It deliberately over-scrubs: any occurrence of a learned name, in any case, is replaced.

## Parked

(none yet)

## Log

- Branch `night-run` created from `6985b31`.
- **M4 done:**
  - package `roadmap`: `Merge`, `Order` (Kahn's algorithm with the largest gap, then the lowest id) and `Next`;
  - a `path_steps` table, and `Path`, `SavePath` and `CompleteStep` in the store;
  - three routes;
  - table tests. One expectation was wrong in my test (the order of tied steps) and was fixed; the code was right.
  - Checks: gofmt, vet and tests clean; 203 subtests pass when run alone; curl smoke test OK.
  - Commit `b162df8`, CI run 47917651425 green on both jobs.
- **Pages done:**
  - refactor: the view builders (`profileView`, `gapView`, `pathView`, `rebuildPath`) return errors instead of writing JSON, so the API and the pages share them; `statusOf` maps store errors to 404 and 409;
  - `ListUsers` in the store;
  - 6 embedded templates;
  - 12 page routes;
  - `TestPages`, 28 standalone cases: each POST is checked for its redirect target, then the page it leads to. HTML escaping is checked too.
  - Checks: gofmt, vet and tests clean; 233 subtests pass when run alone; curl smoke test of the form flow OK.
  - Commit `26d3dd3`, CI run 47919224740 green on both jobs.
- **Agent done (offline):**
  - `internal/llm`:
    - the `Advisor` interface and `Guard`, tested with 15 cases, plus the timeout and `Failing`;
    - the SDK adapter (SDK v1.84.0; the `go` directive stays at 1.26), tested against a local `httptest` server that stands in for the API.
  - `internal/llm/llmtest`: a scripted `Advisor`.
  - `internal/agent`: the tool loop, tested with 14 scripted conversations covering the happy path, a resubmission, a double invalid submission, an unknown tool, bad input, an end turn, a call error, a refusal, max_tokens, too many turns, `fail` and `off`; plus the keyword fallback (8 cases).
  - `internal/eval/score.go`: recall and precision.
  - Fallback eval: explicit 0.97 recall / 0.97 precision; implied 0.00 / 0.00.
  - The store has a `goal_picks` table; `gap.Targets` takes the picks; there is a new API route and a page button.
  - Checks: 284 subtests pass when run alone; curl smoke test with `LLM_MODE=off` and `fail` shows the source and the note; `LLM_MODE=bogus` stops the server.
  - **The live API was never called.**
  - Commit `d0f1d43`, CI run 47922113521 green on both jobs (staticcheck and `-race` included).
- **Scrubber done:**
  - `tools/scrublogs`, with `Scrubber` (`Learn`, then `Scrub`) and `run`;
  - 12 scrub cases, a check that a scrubbed JSONL line is still valid JSON, and end-to-end `run` tests: numbered outputs, `-check` failing on raw files and passing on scrubbed ones;
  - all test data is made up;
  - CLAUDE.md now points to the tool in "Never in the repo".
  - Checks: 300 subtests pass when run alone.
  - Commit `8366b45`, CI run 47923560661 green.
- **README draft done:** `README.md`, covering the five capabilities, the stack, how to run it, `LLM_MODE`, what works without a key, the pages, the API table, a curl session (run against the real binary: all 2xx), the eval (fallback numbers; the live eval is not run yet), tests and CI, the layout and known limits. It is marked as a draft at the top.
