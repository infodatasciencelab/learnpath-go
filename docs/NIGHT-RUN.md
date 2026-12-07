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
