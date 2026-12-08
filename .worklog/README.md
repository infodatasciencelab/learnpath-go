# Work log

Record the decisions that shaped your solution, and why you made them. Pick real choices you had to weigh, not every small step. Judges and reviewers read this alongside your code, demo and agent files.

Keep it short: a few lines per field is enough. Don't put your name or other personal details in this file.

**Decisions and commits:** every commit that carries out decision `Dn` ends with a `Decision: Dn` trailer, so `git log --grep="Decision: D4" --oneline` lists the commits for D4.

## About your build

| | |
|---|---|
| Stack you built in | Go |
| Interface (API, CLI, UI, other) | JSON API plus server-rendered pages (`html/template`) |
| Coding agent(s) and model(s) | Claude Code, Claude Opus 5.5, with the official gopls-lsp plugin |
| LLM used in the agent feature | Claude Haiku 5.5 (`claude-haiku-5-5`) |
| Extensions built, if any | Built on day 5, unattended, then confirmed: dry-run preview of a goal change (API and page); Markdown export of a path (`GET /users/{id}/path.md`); `-seed` demo user |

## Decisions

### D1. Rebuild in a new repo from a written case study, instead of continuing the prototype
- **When:** day 4 · **Area:** agent setup, process
- **Context:** a first prototype, built after kick-off, worked, but its git history, session logs and decision trail had problems. I wrote them up in a case study with Claude in a separate chat, outside this build session (the case study is kept outside this repo), and had to choose how to continue.
- **Options considered:** keep working in the prototype repo; copy its code into a new repo; rebuild step by step from the case study, with the rules written first.
- **Choice:** rebuild step by step.
- **Why:** the prototype worked, but its history could not be fixed without rewriting it, its session logs were incomplete and outside git, and most design choices were taken in a planning session outside the build log, so the judges could not see who decided what. Rebuilding keeps the good design, puts every decision in this session, and starts with the rules that the prototype learned late (`CLAUDE.md`). Trade-off: we spend part of the time again on work that existed.
- **Agent's role:** read the case study, proposed `CLAUDE.md`; I added the decision rule, the folder boundaries, the Go version rule and the work log rules.
- **Commits:** `f5ad368`
- **Looking back:** Yes, I would rebuild again. The prototype taught me the end-to-end flow and what the brief really expected. It was born a prototype and died as one.

### D2. Format Go files after every agent edit with a hook written in Go
- **When:** day 4 · **Area:** agent setup, tooling
- **Context:** the agent writes most of the Go code, and every file must stay gofmt-clean. In the prototype, style problems were found only at review. This Windows PC has no jq and no make.
- **Options considered:** a bash one-liner in `settings.json` that parses the hook JSON with `sed`; a PowerShell hook using `ConvertFrom-Json`; a small Go program run by the hook.
- **Choice:** a Go program, `tools/gofmthook`, run by a Claude Code `PostToolUse` hook on `Edit|Write`.
- **Why:** it parses the hook JSON properly, works the same on Windows, macOS and Linux, and is tested like the rest of the code. The bash version parses JSON with a regex; the PowerShell version breaks on macOS and Linux. The hook always exits 0, so it can never block or undo an edit. It needed `go.mod` now: I set the `go` directive to 1.22, the lowest version our code will need (method patterns in `ServeMux`, per-iteration loop variables), so judges with an older Go can build it; dependencies may raise it later. Trade-off: about 50 lines of Go to maintain, and the first run after a change has to compile.
- **Agent's role:** I set the constraints: it must work on this Windows PC without jq or make, never fail on non-Go files, and never block or undo an edit. The agent proposed three options within them and recommended the Go program; I chose it for the reasons above and asked for the `go.mod` version choice to be recorded here. I also moved the agent's live check out of the hook's own folder, where a scratch file would have broken the hook's build.
- **Commits:** `fc05355`
- **Update (day 4, D6):** the `go` directive is now 1.26, no longer 1.22. The SQLite driver needed it, and I chose its latest version over an old one that kept 1.22. The hook itself still only needs 1.22.
- **Looking back:** I would keep it. With the tools I had, a small Go program was the best choice, and writing the agent's tooling in the stack under review matched what the challenge asks.

### D3. Run CI on GitHub Actions against the minimum and the latest Go
- **When:** day 4 · **Area:** testing, tooling
- **Context:** this PC has no C compiler, so `go test -race` can't run locally, and installing staticcheck was blocked. D2 also claims the code builds with the Go version in `go.mod`, and nothing checked that.
- **Options considered:** CI with the `go.mod` version only; CI with the latest stable Go only; both, as two jobs.
- **Choice:** one workflow on every push and pull request, with two jobs: the `go.mod` version (now 1.22) and stable. Both run `go vet` and `go test -race`; stable also runs gofmt and staticcheck v0.8.2. `GOTOOLCHAIN=local`, no API key, `LLM_MODE=off`.
- **Why:** the minimum job is the only proof of the claim in D2. I develop on Go 1.27, so I would not notice a feature the minimum version lacks; a judge would. `GOTOOLCHAIN=local` makes that job run on the `go.mod` version and fail, instead of quietly downloading a newer toolchain. The stable job matches what we develop with. staticcheck is pinned to v0.8.2, the version the prototype used with Go 1.27, so CI does not change under us. Adding CI before the first push means every later commit is checked while the code is still small. Trade-offs: about ten more lines and a minute of CI for the second job; if it fails for reasons outside our code, we drop it and log why. The module cache is off until there are dependencies.
- **Agent's role:** I asked for CI as its own commit, before the first push with Go code, running gofmt, vet, staticcheck and `go test -race` without an API key. The agent proposed the two-version matrix and the safeguards. I kept both jobs and asked for two changes: pin staticcheck to v0.8.2 instead of `@latest`, and set `GOTOOLCHAIN=local`.
- **Commits:** `4e4f90a`
- **Looking back:** Yes. Testing the oldest Go we support and the newest gives me confidence the app builds for whoever runs it, not only on my machine.

### D4. Reuse the prototype's roles and eval cases, with changes
- **When:** day 4 · **Area:** data, evaluation
- **Context:** the prototype had 4 target roles (skill ids with a minimum level) and 12 hand-labelled eval cases, 4 of them describing the project without naming any technology. Every id and name was checked against `skills.json`: none is missing.
- **Options considered:** write new roles and cases; reuse them unchanged; reuse them with changes.
- **Choice:** reuse them with changes: a slug id per role (`backend-go`, `fullstack-ts`, `cloud-devops`, `ai-engineer`); JavaScript and Node.js at level 3 in the Full-stack TypeScript role; an `implied` field per case instead of an "implied:" prefix in the name; parsers that reject any id or name not in `skills.json`, spelled differently, or listed twice.
- **Why:** the labels were already checked by hand and meet the "at least a third implied" rule (4 of 12); new ones would cost time without being better. Slugs give the API and forms a stable key. Without the two extra skills, a role asking TypeScript at level 4 would ask JavaScript only at level 2, through the ancestor rule. The `implied` field lets the eval report explicit and implied cases separately, so a keyword fallback that only does well on explicit cases can't hide behind one number. 12 cases keep a live eval run at about 40-50 calls. Trade-off: the banking case keeps RabbitMQ as a must although its text only says "a message queue"; it is the only queue in the graph, so the label stays, and the README will say that this case is partly implied.
- **Agent's role:** I asked the agent to review the prototype's two files with me. It checked every id and name against `skills.json` and proposed the changes; I accepted them.
- **Commits:** `88f539b`
- **Looking back:** Yes. It was right to keep what already worked in the prototype, and checking it against the skill graph first made it safe to reuse.

### D5. Embed the data files in the binary through a package at the repo root
- **When:** day 4 · **Area:** architecture, data
- **Context:** the service needs `skills.json`, the roles and the eval cases at runtime. `skills.json` is the starter's file and stays unchanged at the repo root, and `go:embed` only reaches files in the package's own folder or below.
- **Options considered:** a small package at the repo root that embeds the files; read them from disk with paths relative to the repo root; copy `skills.json` into a package folder with `go generate` and embed the copy.
- **Choice:** the root package `learnpath` (`data.go`) embeds `skills.json`, `data/roles.json` and `data/eval_cases.json`, and `Load` parses and validates them at startup.
- **Why:** the binary must run from any folder with the data inside it, and `skills.json` must stay untouched at the root. Reading from disk breaks when the working directory changes; a generated copy can drift from the original. Trade-offs: a Go file at the repo root, a less common layout; changing the data needs a rebuild.
- **Agent's role:** the agent pointed out that `go:embed` can't reach a parent folder and proposed the three options, recommending the root package. I chose it for the reasons above.
- **Commits:** `88f539b`
- **Looking back:** Right for a demo that must run with one command. In a real product I would move the roles to the database, so they can change without a rebuild.

### D6. Use the latest SQLite driver and raise the Go minimum to 1.26
- **When:** day 4 · **Area:** dependencies, tooling
- **Context:** `modernc.org/sqlite` (pure Go, no CGO) is the allowed SQLite driver. The agent measured, in a scratch module, which `go` directive each version forces: the latest, v1.64.0, needs 1.26; v1.39.0 needs 1.23; v1.36.1 is the newest that keeps 1.22.
- **Options considered:** latest driver with Go 1.26; v1.36.1 keeping Go 1.22; v1.39.0 with Go 1.23.
- **Choice:** v1.64.0; `go.mod` says `go 1.26.0`, still with no `toolchain` line. The CI "minimum" job follows `go.mod`, so it now tests 1.26.
- **Why:** a two-year-old driver without later fixes is a worse trade than a higher minimum Go, and the Anthropic SDK will likely raise the directive anyway. 1.26 is the oldest Go release still supported, and older toolchains (1.21 and later) download it automatically. Trade-off: a judge with an old Go and `GOTOOLCHAIN=local` can't build without upgrading. This changes the claim in D2.
- **Agent's role:** the agent measured the directive per driver version and recommended the latest. I chose it for the reasons above and asked for D2 to be updated.
- **Commits:** `c3d3039`
- **Looking back:** Yes. The database is central to the app, so a current driver matters more than a low Go minimum.

### D7. Store years of experience per skill
- **When:** day 4 · **Area:** data model
- **Context:** the skill profile has levels 1-5 per skill, and the spec also asks for years of experience.
- **Options considered:** years per skill; one overall number on the profile; both.
- **Choice:** each profile skill has a level and optional years (0 means not given, at most 60).
- **Why:** the persona is a developer with years of Python and none of Go; one overall number can't express that, and the coach can use "8 years of Python" as context. Trade-off: one more field per skill in the form.
- **Agent's role:** the agent proposed the three options and recommended per skill; I chose it.
- **Commits:** `c3d3039`
- **Looking back:** Yes. A single number was too coarse to show which skill dominates a developer's background. Per skill it is clear, and the coach later relied on it.

### D8. JSON API under /api/users, pages without the prefix
- **When:** day 4 · **Area:** API design
- **Context:** the service has a JSON API and server-rendered pages, and each needs URLs.
- **Options considered:** JSON under `/api/users/...` with pages at `/users/...`; the same layout named `/api/profiles/...`; one URL per resource, with the `Accept` header choosing HTML or JSON.
- **Choice:** `POST /api/users`, `GET /api/users/{id}`, `PUT` and `DELETE /api/users/{id}/skills/{skillID}`, `PUT /api/users/{id}/goal`. Gap and path routes will follow the same shape.
- **Why:** the `/api` prefix keeps JSON and pages apart, so curl calls and tests are unambiguous. "users" is the name a reader expects: gap, goal and path all belong to a user. Content negotiation adds two formats to every handler for no gain here.
- **Agent's role:** the agent proposed the three layouts and recommended `/api/users`; I chose it for the reasons above.
- **Commits:** `c3d3039`
- **Looking back:** Yes. Separate paths for the API and the pages stayed clear while testing, with curl and in the browser.

### D9. A new-stack goal targets that one skill at working level
- **When:** day 4 · **Area:** domain model
- **Context:** a goal can be a role, a project or a new stack (one skill, such as Golang). The gap needs to know which skills a stack goal requires. In the graph, Golang has no children, Python has 6 and JavaScript 9 (including jQuery, Cypress and JSON).
- **Options considered:** the stack skill alone at level 3, plus its ancestors at 2; the stack skill plus all its children in the graph at 2; borrow the requirements of a role that includes the skill, falling back to the skill alone.
- **Choice:** the stack skill alone at level 3 (working), plus its ancestors at 2 like any required skill.
- **Why:** the three goal kinds must stay distinct and easy to explain: a role is everything around a job, a stack is getting to work in one technology, a project is picked by the agent. Children in the graph are what the file happens to contain, not what learning a language means. Trade-off: a stack goal gives a short path (one step for Go).
- **Agent's role:** the agent checked how many children the main stacks have in the graph, proposed the three options and recommended the first. I chose it for the reasons above.
- **Commits:** `6985b31`
- **Looking back:** Yes, it matched what I expected. A stack goal is direct and follows that one technology, while a role such as AI Engineer is broader and needs several skills across stacks.

### D10. Manual gap changes belong to the user and survive a goal change
- **When:** day 4 · **Area:** domain model
- **Context:** the user can add a skill to the gap or remove one, and those choices must survive recomputation. It was open whether a goal change counts as recomputation or resets them.
- **Options considered:** manual changes belong to the current goal and are reset when it changes; they belong to the user and survive a goal change.
- **Choice:** they belong to the user. One change per skill (an addition at a level, or a removal), stored apart from the goal. The gap lists every manual change and marks manual additions with the reason `manual`; each change can be undone with `DELETE /api/users/{id}/gap/manual/{skillID}`. Removals apply before ancestors are added: ancestors come in only for skills that stay in the gap.
- **Why:** an explicit choice must not be dropped silently. To limit stale entries, the gap marks every manual addition and removal as manual, and each one can be undone. A removed skill must not leave behind a foundation step that leads nowhere: removing REST API also drops API, unless another remaining skill needs it. Trade-off: after a goal change, an old manual change can still shape the gap until the user undoes it.
- **Agent's role:** the agent raised the question, because `CLAUDE.md` said "survive recomputation" without saying whether a goal change counts. I chose this option, added the marking and undo, and asked for the domain rule to say it plainly. The agent's first version kept a removed skill's ancestors, a choice it had made without asking; it flagged this at review, and I changed it so that they are dropped.
- **Commits:** `6985b31`
- **Looking back:** Yes. A manual change is the user's own choice and must be respected. When I remove a skill, the foundations that were there only for it should go too.

### D11. Let the agent work unattended for one night, on a separate branch
- **When:** day 4 · **Area:** process, agent setup
- **Context:** after M3 it was evening on day 4. The video is recorded on day 5, and a lot of work was still left: path and progress, pages, the agent feature, a log scrubber and the README. Every step so far had waited for my approval.
- **Options considered:** stop for the night and continue together on day 5; let the agent continue alone with the usual approval rules (it would stop at the first question); let it continue alone under special rules for one night.
- **Choice:** one unattended night on branch `night-run`, started from `main` at `6985b31`. The scope, in order: M4 (path and progress); pages for profile, gap and path; the agent feature offline only (Advisor, Guard, keyword fallback, a tool loop tested with scripted responses, `LLM_MODE`, eval in fallback mode); a tested session-log scrubber; a README draft. For this night only, the agent commits and pushes `night-run` without my approval, one commit per milestone with the usual checks and trailers. Open decisions take the agent's recommended option and are logged as "taken unattended, to be confirmed". Hard limits: never call the live Anthropic API, never touch `main`, never amend or rewrite a commit, nothing outside the repo, no secrets. A blocked item is parked in `docs/NIGHT-RUN.md`, never a reason to stop.
- **Why:** the time left before the video is short, and the work above is well specified by the spec, `CLAUDE.md` and the decisions so far. A separate branch keeps `main` clean: I review the night's commits in the morning and fast-forward `main` myself, or fix forward. The live API stays off because the agent feature is not done until I test it live myself. Trade-off: decisions taken overnight are mine to confirm in the morning, and may need follow-up commits.
- **Agent's role:** I set the scope, the order, the rules for being blocked and the hard limits, and gave the remaining design decisions (one step per skill, our own tool loop, read-only tools, submission with level and reason, fallback with source). The agent runs the night and keeps `docs/NIGHT-RUN.md` up to date.
- **Commits:** added in the next commit
- **Looking back:** Yes. With firm guardrails, a separate branch and no live API calls, the code stayed safe and I got the most out of the agent. Next time I would also isolate the local environment, not only the branch.

### D12. Path API and merge details (taken unattended, confirmed on day 5)
- **When:** day 4, night run · **Area:** API design, domain model
- **Context:** M4 needs a way to build the path, mark steps done and merge after a goal change. My instructions settled one step per skill (current level to target, and completing it raises the level) and the merge rule in `CLAUDE.md`; the API shape and two edge cases were open.
- **Options considered:** rebuild the path automatically on every goal or skill change, or with an explicit POST; for a done step whose skill a new goal needs at a higher level: reopen it, add a second step, or keep it done and report it.
- **Choice:** `GET /api/users/{id}/path` shows the saved path and never rebuilds it. `POST /api/users/{id}/path` merges the current gap into it and returns a summary of the changes (`added`, `obsoleted`, `kept`, `kept_done`, `done_still_missing`). `POST /api/users/{id}/path/steps/{skillID}/done` marks a step done and raises the profile level to the step's target, in one transaction; it never lowers a higher level, repeating it changes nothing, and an obsolete step gives 409. A done step always stays done; if a new goal needs that skill at a higher level, the summary lists it under `done_still_missing`, and the gap still shows it. An obsolete step needed again is added back as todo. Path order uses Kahn's algorithm, picking the largest missing level first, then the lowest id, among the steps whose ancestors are already placed.
- **Why:** an explicit rebuild keeps the existing routes unchanged and makes the merge summary visible, which is what the progress check has to show. Keeping a done step done follows the rule in `CLAUDE.md` to the letter; reopening it would change it. Trade-off: after a goal change the path is stale until it is rebuilt, and a skill needed at a higher level after being done is not yet a step in the path.
- **Agent's role:** taken unattended by the agent, following the recommended option. I reviewed and confirmed it on day 5.
- **Commits:** `b162df8`
- **Looking back:** Yes. I can add and remove as much as I want without the path changing under me, and it updates only when I decide, with one explicit button.

### D13. Pages: forms with POST-redirect-GET over the same views as the API (taken unattended, confirmed on day 5)
- **When:** day 4, night run · **Area:** UI, API design
- **Context:** my instructions fixed plain server-rendered HTML, minimal styling, and the same use cases as the API. The routes, the form handling and how a page shows the merge summary were open.
- **Options considered:** pages that call the JSON API from JavaScript; server-rendered forms that redirect after each POST; server-rendered forms that render the result directly.
- **Choice:** server-rendered pages under `/users/{id}` (profile), `/users/{id}/gap` and `/users/{id}/path`, plus a home page at `/` that lists users and creates one. Each change is a form POST that redirects (303) back to its page. The one exception is "Update the path", which renders the path page directly so it can show the summary of changes. Pages render the same view structs the JSON API returns. Templates are embedded and parsed once in `web.New`, which now returns an error. A page is rendered into a buffer first, so a template error becomes a clean 500. Skills are picked from a select box sorted by name.
- **Why:** no JavaScript means no toolchain, in line with `CLAUDE.md`. Redirecting after POST means a refresh never repeats a change. Sharing the views keeps pages and API from drifting apart. Trade-off: no inline validation; an invalid form shows an error page, and the browser's back button returns to the form.
- **Agent's role:** taken unattended by the agent, following the recommended option. I reviewed it, tried the pages and confirmed it on day 5.
- **Commits:** `26d3dd3`
- **Looking back:** The pages do the job: every capability is on screen. But they are plain. With more time I would add more context for the user and polish the look.

### D14. Project-goal agent, built and tested offline (details taken unattended, confirmed on day 5)
- **When:** day 4, night run · **Area:** AI feature
- **Context:** my instructions fixed the design: our own tool loop (not the SDK runner) so tests can replay scripted responses; read-only tools; the model submits skills with a level and a reason; the server validates and sends errors back once; any failure falls back to keyword search; every answer carries its source; never call the live API tonight. The rest was open.
- **Options considered:** for where the picks live: recompute them on every gap request, or store them with the goal; for the default `LLM_MODE`: live when a key is present, or off; for the fallback: plain name matching, or name matching plus aliases.
- **Choice:** `internal/llm` holds a provider-neutral `Advisor` interface and a `Guard`, which sets a per-call deadline, checks the stop reason first (refusal, max_tokens, anything unknown) and then every block (types, ids, valid JSON input, size limits). Behind it: the live adapter over the official SDK (v1.84.0, `claude-haiku-5-5`, one SDK retry, default `tool_choice`, no prefill), `Failing` for `LLM_MODE=fail`, and a scripted fake in `llmtest`. `internal/agent` runs at most 8 turns with `search_skills`, `skill_details` and `submit_skills`. A submission needs 1-12 existing, distinct skills, each with a level from 1 to 5 and a reason of 1-200 characters, and no unknown fields; an invalid one is sent back once with every problem listed, and a second one falls back. The fallback matches whole words of skill names plus spelling variants and abbreviations (`go`, `postgres`, `k8s`…), never concepts, at level 3. Picks are stored per user in `goal_picks` with their source, cleared when the goal changes, and used by a project goal's gap. `POST /api/users/{id}/goal/skills` (and a button on the profile page) runs the agent, capped at 90 seconds. `LLM_MODE` unset means `live` with `ANTHROPIC_API_KEY` set and `off` without (changed on day 5); `live` without a key warns and uses the fallback; an unknown value stops the server. The eval scores recall and precision per case, averaged over explicit, implied and all cases; the fallback eval runs in CI, the live one only with `LLM_MODE=live` and `EVAL_LIVE=1`.
- **Why:** stored picks keep the gap, the path and the pages deterministic between model calls, and a GET never calls the model. Live by default only with a key, because a judge who sets the key expects the agent to work, and without one nothing can be spent; CI sets `LLM_MODE=off` and has no key. (The night run had chosen off by default; I changed it on day 5 for this reason.) Spelling-only aliases keep the fallback honest: 0.97 recall and 0.97 precision on the explicit cases, 0.00 on the implied ones, which is the gap the agent is meant to close. The adapter is tested against a local HTTP server that plays the API, so the request shape and the response mapping are checked without a key. Trade-off: the agent is not done until it has run live.
- **Agent's role:** taken unattended by the agent, within the design I set. On day 5 I reviewed it and changed the `LLM_MODE` default. The live eval ran unattended on day 5 with one prompt revision; I confirmed the revised prompt, and both runs stay reported in `docs/eval/`. I tested the agent live in the browser, in live and fail mode, and with the live smoke test and the eval behind it, confirmed the rest on day 5.
- **Commits:** `d0f1d43`
- **Looking back:** Yes, and I would keep the honest prompt. A precision of 0.90 is a good result. The fallback's 0.65 is low, but that gap is exactly what the agent is there to close.

### D15. Scrub session logs with a tested Go tool (details taken unattended, confirmed on day 5)
- **When:** day 4, night run · **Area:** tooling, privacy
- **Context:** the session logs go into `agent-logs/` at the end. In the prototype, scrubbing was a manual step. They contain local paths with the Windows user name, emails, session and request ids, and could contain a key pasted by mistake. My instructions asked for a tested Go tool that scrubs home paths, the Windows user name, emails, ids and anything shaped like an API key.
- **Options considered:** a list of `sed` commands; a Go tool with fixed names passed on the command line; a Go tool that learns the user names from the home paths in the logs. On day 5, after the first real run: learn only from the logs' `cwd` fields; keep learning from text with a stoplist of placeholder words; or no learning, `-name` only.
- **Choice:** `tools/scrublogs`. It first reads every input file and learns the user name from the home folder in each JSON line's top-level `cwd` field (changed on day 5: free text is never read), plus any `-name` given. Home paths (`C:\Users\NAME` with one or two backslashes, `/c/Users/NAME`, `/home/NAME`, `/Users/NAME`) are matched case-sensitively. Then it replaces API keys and tokens (`sk-ant-…`, `sk-…`, `ghp_…`, `github_pat_…`, `AKIA…`, bearer and `api_key=` values) with `<api-key>`; UUIDs with `<uuid>` and prefixed ids (`msg_`, `req_`, `toolu_`, `org_`, `acct_`…) with `<id>`; emails with `<email>` (except `noreply@anthropic.com`); home folders with `~`; and every other mention of a name, as a whole word in any case, with `<user>`. Outputs are renamed `session-01.jsonl`…, because session file names are UUIDs. `-check` re-scans and exits 1 if anything is still found.
- **Why:** learning the Windows user name from the logs means it does not have to be typed on a command line. The first real run, on day 5, learned 30 "names" from free text: routes (`{id}`, `1`, `%d`), template variables and example paths (`NAME`, `user`), and replaced them inside longer words, so the export was private but unreadable. The `cwd` field is written by Claude Code itself and holds only real folders; whole words keep `users` and `userID` intact. The tests now include each of those failures, all with made-up names, and check that a scrubbed JSONL line is still valid JSON. Trade-off: a name that appears only outside `cwd`, or written as a pattern such as a character class, must be passed with `-name` (its fragment too), so the final check stays a case-insensitive substring search, stricter than the tool.
- **Agent's role:** taken unattended by the agent, within the scope I set. I reviewed and confirmed it on day 5. The tool was not run on the real logs that night, because they live outside the repo. On day 5 the agent's first real run showed the over-scrubbing; it proposed the three fixes above, and I chose the first and set the final checks.
- **Commits:** `8366b45`; the day-5 fix: `git log --grep="Decision: D15"`
- **Looking back:** Tested on made-up data, so I expect it to behave as designed. The real proof comes when it runs on the actual logs, and I will check the result by hand. On the real logs: the first run garbled them, and the `cwd` fix made them readable and private. My search by hand found two occurrences of my first name left, right after a JSON `\n` escape in git's `user.name` output, where the whole-word match sees no boundary. I left them: my first name is already public as the commit author. No real key was in the log.

### D16. Send the model's thinking blocks back unchanged in the tool loop
- **When:** day 5 · **Area:** AI feature
- **Context:** the first live smoke test fell back on both projects. Claude Haiku 5.5 thinks by default, its responses can contain `thinking` blocks, and the Guard rejected them as an unknown type. The SDK docs say a thinking block comes back with empty text and a `signature`, must be sent back unmodified with the tool results, and the history must stay append-only.
- **Options considered:** keep the blocks and send them back unchanged; turn thinking off in the request; drop them in the Guard.
- **Choice:** keep them. `llm.Block` carries `thinking` (text and signature) and `redacted_thinking` (data) as opaque fields, mapped both ways with the SDK's own types. The Guard requires a signature or data and caps each field at 256 KiB. The agent sends every response back as it came and reads only tool calls. The thinking text is never stored or logged. `max_tokens` per call goes from 1024 to 4096, because thinking counts toward it.
- **Why:** it is the correct handling, and the reasoning should help most on the implied cases, where the agent has to beat the fallback. Turning thinking off would lose that; dropping the blocks edits the history, which the API rejects. In the rerun smoke test the model answered both projects: 6 skills in 2 turns (3.2 s) for the explicit one, 10 in 5 turns (10.8 s) for the implied one. Trade-off: more tokens per turn and a slower implied case.
- **Agent's role:** the agent's smoke test found the failure, and it proposed the three options. I chose the first for the reasons above, and asked it to check the SDK docs before writing code and never to store or log the thinking text.
- **Commits:** `40c5413`
- **Looking back:** Fake tests only proved the code matched my assumptions about the model. The first live call showed one was wrong, and the Guard turned it into a fallback, not a crash. I would run a live test much earlier.

### D17. Coach one todo step on request, through a single tool, with a fixed fallback text (taken unattended, confirmed on day 5)
- **When:** day 5 · **Area:** AI feature
- **Context:** my instructions fixed the shape (an analogy to the user's strongest skill, exactly two pitfalls, a first exercise), POST only, stored, shown with its source, the same Guard, field-by-field checks, limits stated in the prompt, a deterministic fallback. Open: what triggers it, how the answer is structured, how coaching survives path rebuilds.
- **Options considered:** coach every new step after a path rebuild, or one step per click; a `submit_coaching` tool, or JSON in text; coaching stored with the step, or in its own table.
- **Choice:** `POST /api/users/{id}/path/steps/{skillID}/coach` (and a "Coach me" button) coaches one todo step through one tool, with one retry after the server lists the problems. Checks: no unknown fields, analogy 1-300 characters naming the strongest skill (highest level, then most years), exactly two different pitfalls of 1-200, exercise 1-300. Stored in `step_coaching` with the target level it was written for; the path shows it only while that target holds.
- **Why:** one step per click keeps the cost visible (1-2 calls) and a rebuild free. A tool gives a fixed shape without JSON parsing of prose. Its own table survives rebuilds, which rewrite `path_steps`. The first live smoke test fell back twice: analogies of 316 and 301 characters. The prompt now asks for about two thirds of each limit; then both steps passed in one turn. Trade-off: the user has to click per step.
- **Agent's role:** taken unattended by the agent, within the shape I set. I reviewed it, tried it in the browser and confirmed it on day 5.
- **Commits:** `48355b1`
- **Looking back:** The advice was fairly useful. The practical lesson: the model overran the stated length limits until the prompt asked it to aim for two thirds of them.

## Anything else

Optional: known limitations, shortcuts you took because of the five-day window, or what you'd build next.

**Reuse from a first prototype.** This repo rebuilds an earlier prototype (D1). Reused: its design, as written up in a case study kept outside the repo, and its target roles and eval cases, with the changes in D4. No code was copied from it. **"Looking back" entries:** I dictated them in Italian and put them into English with Claude in a separate chat, outside this build session; the agent inserted them word for word.
