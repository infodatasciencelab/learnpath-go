# Live eval

The agent (Claude Haiku 5.5 with three read-only tools) against the keyword
fallback, on the 12 hand-labelled cases in `data/eval_cases.json`: 8 that name
their technologies ("explicit") and 4 that only imply them ("implied").
Recall = must skills found / must skills; precision = returned skills that are
must or allowed / returned skills; both are averaged per case.

Two runs, one each, on day 5. Both are reported; the second prompt is the one
the code ships with.

| Cases | Run 1 recall | Run 1 precision | Run 2 recall | Run 2 precision | Fallback recall | Fallback precision |
|---|---|---|---|---|---|---|
| explicit (8) | 1.00 | 1.00 | 0.97 | 0.94 | 0.97 | 0.97 |
| implied (4) | 1.00 | 1.00 | 1.00 | 0.82 | 0.00 | 0.00 |
| all (12) | 1.00 | 1.00 | 0.98 | 0.90 | 0.65 | 0.65 |

| | Run 1 | Run 2 |
|---|---|---|
| Answered by the model | 12 of 12 | 12 of 12 |
| Model turns (= API calls, no retries) | 46 | 50 |
| Turns per case | 2-5 | 3-5 |
| Time per case | 3.2-8.5 s | 4.9-10.9 s |
| Total time | 69.5 s | 80.8 s |

Per-case tables: [run 1](live-run-1.md), [run 2](live-run-2.md) (run 2 also
lists every pick with its level).

## Why there are two runs

Run 1 used the original prompt, which gave one example of an implied skill:
*apps that "run in containers" imply Docker*. One implied case, "containers
and pipeline", describes "small services that run in containers": the example
leaked part of that case's answer. The first live smoke test had also shown
the agent naming a stack that the description did not name (React and Node
for an online shop).

The one allowed revision replaced that sentence with:

> Include skills the description implies without naming them: think about
> what the project must do (for example, "users upload photos" implies file
> storage). Name a specific language, framework or vendor only when the
> description names it or when it is the de facto standard for what is
> described; otherwise prefer the general skill.

## What the numbers say, and what they don't

- The agent closes the gap the fallback leaves: on the implied cases the
  fallback finds nothing (0.00), the agent finds every must skill in both runs.
- The revision did not help. Recall stayed about the same; precision fell from
  1.00 to 0.90, from extra picks such as Mobile and Automation Testing for the
  banking backend, Data Engineering for the iPhone app and the RAG assistant,
  and React.js and Docker for the docs chatbot. "Prefer the general skill"
  probably invited some of the general picks, and the instruction not to name
  unnamed stacks was not followed every time. The leaked case scored 1.00 / 1.00
  with both prompts, so the leak did not change its score.
- In run 2 the agent missed RabbitMQ for "a message queue for payments" (the
  label is partly implied, see D4); the fallback misses it too.
- Each run is a single sample of a non-deterministic model on 12 cases, so a
  difference of a few hundredths is within run-to-run noise. The allowed lists
  are generous, which raises precision for both the agent and the fallback.

## Reproduce

```sh
LLM_MODE=live EVAL_LIVE=1 EVAL_MAX_CALLS=60 EVAL_REPORT=$PWD/docs/eval/live.md \
  go test ./internal/agent -run '^TestLiveEval$' -v
```

`EVAL_MAX_CALLS` is a hard cap: an SDK middleware counts every request,
retries included, and refuses to send past it. The fallback-only eval runs in
CI: `go test ./internal/agent -run TestFallbackEval -v`.
