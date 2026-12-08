# learnpath-go — spec

A Go service that turns a user's skills and goal into a learning path over the
Proxify skill graph (`skills.json`). JSON API plus server-rendered pages.
Single-user demo: no authentication.

## Capabilities

| Capability | Done when |
|---|---|
| Skill profile | A user can be created, given skills (level 1-5, years of experience) and one goal (role, project or new stack) through the API and a page; data survives a restart (SQLite). |
| Gap analysis | For the goal, the service lists missing skills with current and target level, including ancestors at level 2; the user can add or remove skills, and those choices survive recomputation. |
| Learning path | Missing skills become ordered steps: parent first, then largest gap, then id. Same input, same order. |
| Progress check | A step can be marked done; the service names the next step; changing the goal merges the path (done stays done, unneeded becomes `obsolete`, new steps added) and returns a summary of the changes. |
| Agent feature | For a project goal, an agent with read-only tools picks the required skills; on any LLM failure a keyword fallback answers instead, and the response says which (`source`). A coach adds an analogy, two pitfalls and a first exercise to a step still to do, on request (D17). Eval shows recall and precision, agent vs fallback, explicit vs implied cases. |

Extensions: dry-run preview of a goal change (nothing saved); Markdown export of a path. Both built.

## Milestones

Each milestone is built in one go, then reviewed (checks, curl calls, staged
files, commit message) and committed with the user's approval. It ends with a
push and green CI.

Rows are in the order the milestones were built: M6 (pages) came before M5
(agent) in the night run. M4 to M8 were built on the `night-run` branch (D11)
and fast-forwarded to `main` after review.

| # | Milestone | Done when | Status |
|---|---|---|---|
| M0 | Setup | CLAUDE.md, gofmt hook, CI green, pushed. | Done, day 4 (D1-D3) |
| M1 | Data | The graph, the roles and the eval cases load; tests check every role skill id and case skill name against `skills.json`, and that every ancestor chain ends at a root. | Done, day 4 (D4, D5) |
| M2 | Profile | SQLite store and profile API; store tests run on `:memory:`; curl creates, reads and updates a profile. | Done, day 4 (D6-D8) |
| M3 | Gap | Gap for role and new-stack goals, with manual additions and removals that survive recomputation; table tests. | Done, day 4 (D9, D10) |
| M4 | Path and progress | Ordered steps, mark done, next step, merge on goal change with a summary of the changes. | Done, night run (D12) |
| M6 | Pages | Minimal pages for profile, gap, path, progress and the agent; the whole flow works in a browser. | Done, night run (D13) |
| M5 | Agent | Guard, project-goal agent, keyword fallback, eval; the fallback eval runs in CI; one live run gives recall and precision. | Done: offline in the night run (D14), live on day 5 (D16, two eval runs) |
| M7 | Coach | Coaching for a step, with a fallback text on failure. | Done, day 5: on request per step, not automatic (D17) |
| M8 | Extensions | Dry-run preview of a goal change, then Markdown export. | Done, day 5; also a `-seed` demo user and an AI mode badge |
| M9 | Delivery | README with run steps and eval numbers, work log complete, video recorded, session logs exported last. | README done; open: "Looking back", video, session logs |

## Open decisions

All settled; each is a `Dn` entry in the work log. Role and eval data
formats are agreed (D4, M1).

| Milestone | Decision | Settled |
|---|---|---|
| M1 | Loading the data files: embedded in the binary or read from disk. | D5 |
| M2 | Years of experience per skill or overall; API resource names. | D7, D8 |
| M3 | New-stack goal: how it maps to target skills. | D9 |
| M4 | Path steps: one per skill or one per level. | D12 |
| M5 | Target level for skills the agent picks; SDK tool runner or our own loop. | D14 |
| M7 | Coach length limits; on-demand as well as automatic, or automatic only. | D17 |

## Time plan

The plan as written on day 4. In practice M4, M6 and an offline M5 ran in the
unattended night run; the live eval, M7 and M8 in the unattended day-5 run;
the rest of day 5 went to review, live tests and fixes. Nothing was cut.

**Tonight, day 4 (about 3 h):** spec commit (0:00-0:15) · M1 with D4
(0:15-0:55) · M2 (0:55-1:55) · M3 (1:55-2:50) · CI check (2:50-3:00).

**Tomorrow, day 5 (about 4 h, then the video):** M4 (0:00-0:45) · M5
(0:45-2:00) · M6 (2:00-2:40) · M7 (2:40-3:05) · M8 (3:05-3:20) · M9 README,
work log, video script, rehearsal (3:20-4:00).

**After the video, before Wed 9 Dec 09:00 CET:** "Looking back", session-log
export.

**If late, cut in this order:** Markdown export; dry-run preview; automatic
coaching (keep an on-demand button, or drop the coach); page polish.
**Never cut:** the five capabilities on screen, Guard and fallback, eval
numbers, README, work log, session-log export.
