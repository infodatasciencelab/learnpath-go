# Night run — day 4 to day 5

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
| 2 | Pages for profile, gap and path | in progress |
| 3 | Agent, offline: Advisor, Guard, fallback, scripted tool loop, LLM_MODE, fallback eval | to do |
| 4 | Session-log scrubber tool | to do |
| 5 | README draft | to do |

## Decisions taken unattended (to be confirmed)

- **D12, path API and merge details.**
  - `GET /api/users/{id}/path` reads the saved path; `POST` on the same URL rebuilds it by merging the current gap, and returns a summary of the changes; `POST .../path/steps/{skillID}/done` marks a step done.
  - Completing a step raises the profile level to the step's target in the same transaction, and never lowers it.
  - A done step always stays done. If a new goal needs that skill higher, it is listed under `done_still_missing`, not reopened.
  - An obsolete step needed again comes back as todo, counted as `added`.
  - Completing an obsolete step returns 409.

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
