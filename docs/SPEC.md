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
| Agent feature | For a project goal, an agent with read-only tools picks the required skills; on any LLM failure a keyword fallback answers instead, and the response says which (`source`). A coach adds an analogy, two pitfalls and a first exercise to new steps. Eval shows recall and precision, agent vs fallback, explicit vs implied cases. |

Extensions: dry-run preview of a goal change (nothing saved); Markdown export of a path.

## Milestones

Each milestone is built in one go, then reviewed (checks, curl calls, staged
files, commit message) and committed with the user's approval. It ends with a
push and green CI.

| # | Milestone | Done when |
|---|---|---|
| M0 | Setup | CLAUDE.md, gofmt hook, CI green, pushed. **Done.** |
| M1 | Data | The graph, the roles and the eval cases load; tests check every role skill id and case skill name against `skills.json`, and that every ancestor chain ends at a root. |
| M2 | Profile | SQLite store and profile API; store tests run on `:memory:`; curl creates, reads and updates a profile. |
| M3 | Gap | Gap for role and new-stack goals, with manual additions and removals that survive recomputation; table tests. |
| M4 | Path and progress | Ordered steps, mark done, next step, merge on goal change with a summary of the changes. |
| M5 | Agent | Guard, project-goal agent, keyword fallback, eval; the fallback eval runs in CI; one live run gives recall and precision. |
| M6 | Pages | Minimal pages for profile, gap, path, progress and the agent; the whole flow works in a browser. |
| M7 | Coach | Coach notes on new steps after a POST that changes the path; fallback text on failure. |
| M8 | Extensions | Dry-run preview of a goal change, then Markdown export. |
| M9 | Delivery | README with run steps and eval numbers, work log complete, video recorded, session logs exported last. |

## Open decisions

Each is settled when its milestone starts: options, a recommendation, the
user's choice, a `Dn` entry. Role and eval data formats are agreed (D4, M1).

| Milestone | Decision |
|---|---|
| M1 | Loading the data files: embedded in the binary or read from disk. |
| M2 | Years of experience per skill or overall; API resource names. |
| M3 | New-stack goal: how it maps to target skills. |
| M4 | Path steps: one per skill or one per level. |
| M5 | Target level for skills the agent picks; SDK tool runner or our own loop. |
| M7 | Coach length limits; on-demand as well as automatic, or automatic only. |

## Time plan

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
