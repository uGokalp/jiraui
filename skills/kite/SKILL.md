---
name: kite
description: Read Jira Data Center with the kite CLI. Use when a task names a Jira issue key (PROJ-123), needs a JQL search, my assigned issues, a sprint, a board or a saved filter, or needs Jira data written to a file.
---

# kite

`kite` reads Jira with the Kite app's sign-in, so there is no token to handle. `kite schema` prints every command, flag and field as JSON; read it once when a flag here is not enough.

## Pick the command

- One or a few issues, to read: `kite issue KEY [KEY...]`. Markdown with description, links and the latest 20 comments.
- Issues matching something: `kite search 'JQL'`, `kite mine`, `kite sprint ID`, `kite filter NAME`. TSV, 50 rows.
- Ids to feed those: `kite sprints` (my active sprints), `kite sprints --board ID`, `kite boards -p KEY`, `kite filters`, `kite projects`.
- Something already seen on this machine, instantly and without the network: `kite local 'words or KEY'`.

## Keep the output small

- Ask for the columns the task needs: `--fields key,status,assignee`, or add to the defaults with `--fields +labels,sprints`. A narrow list also makes the search itself faster.
- Descriptions are the costliest field: `-d plain` for one line, `-d none` to drop them; `--comments 3` for the latest three.
- When the result is data to process rather than read (more than ~30 issues, an export, input for a script), write it to a file: `--all -o issues.jsonl`. stdout then carries only `{path, count, total, preview}`; open the file with `jq` or code for the parts you need.
- TSV escapes tabs and newlines as `\t` and `\n`; use `-f json` or `-f ndjson` when a value's text must be exact.
- A list that was cut says so on stderr (`50 of 312 issues`); raise `--limit` or use `--all -o`.

## Speed

The site is often slow. `--max-age 10m` answers an issue from the cache when it is newer than that; `--offline` answers only from the cache. Use them when re-reading issues within a task.

## Errors

Errors are one JSON line on stderr: `{"error", "message", "hint"}`. Act on the exit code:

- 2 `usage`: fix the command; the message names the bad flag or field.
- 3 `not_found`: the key or filter does not exist, or is hidden from this user.
- 4 `not_signed_in` / `unauthorized` / `keychain`: stop and tell the user to sign in under Kite → Settings, or to approve kite in the macOS keychain prompt.
- 5 `network` / `offline_miss`: retry with `--max-age 1h`, or use `kite local`.
