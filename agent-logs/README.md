# Agent logs

The Claude Code session log of this build, scrubbed with `tools/scrublogs`
(see D15 in the work log).

| File | What it is |
|---|---|
| `session-01.jsonl` | The whole build session, one JSON object per line: messages, tool calls and results. The copy was taken during the export step on day 5, so the last minutes (the checks and the final commit) are not in it. |
| `session-02.txt` | One long tool result that Claude Code stored next to the session log instead of inside it. |

## What was removed

| Placeholder | What it replaces | Count |
|---|---|---|
| `<api-key>` | API keys and tokens (the made-up keys in the tests; no real key was in the log) | 41 |
| `<email>` | Email addresses, except `noreply@anthropic.com` | 112 |
| `~` | Home folders (`C:\Users\…`, `/c/Users/…`) | 8,433 |
| `<user>` | The Windows user name (learned from the log's `cwd` fields) and the author's names, passed on the command line only | 1,004 |
| `<uuid>` | UUIDs (session and message ids) | 16,168 |
| `<id>` | API ids (`msg_`, `req_`, `toolu_`…) | 6,328 |

`scrublogs -check` reports the copies clean. A stricter case-insensitive
substring search for each real name, name fragment, the personal email and the
Windows user name finds nothing, with one exception:

- **Two occurrences of the author's first name remain**, in git's `user.name`
  output, right after a JSON `\n` escape: the `n` of the escape is a letter, so
  the whole-word match sees no word boundary there. They were left as they are:
  the first name is already public as the commit author.
- `sk-ant` appears 60 times, only as a prefix in regex patterns, search
  commands and prose (`sk-ant-…`); the longest continuation is 9 characters.
  No key.

## What is not here

Planning (the case study and the rules written before the build) and the
English wording of the "Looking back" entries were done with Claude in a
separate chat, which cannot be exported as a Claude Code session log.
