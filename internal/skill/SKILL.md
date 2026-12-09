---
name: kite
description: Read and change Jira Data Center with the kite CLI. Use when a task names a Jira issue key (PROJ-123), needs a JQL search, my assigned issues, a sprint, a board or a saved filter, needs Jira data written to a file, or should comment on, move, assign or edit an issue.
---

# kite

`kite` reads and changes Jira with the Kite app's sign-in, so there is no token to handle. `kite schema` prints every command, flag and field as JSON; read it once when a flag here is not enough.

## Pick the command

- One or a few issues, to read: `kite issue KEY [KEY...]`. Markdown with description, links and the latest 20 comments.
- Issues matching something: `kite search 'JQL'`, `kite mine`, `kite sprint ID`, `kite filter NAME`. TSV, 50 rows.
- Ids to feed those: `kite sprints` (my active sprints), `kite sprints --board ID`, `kite boards -p KEY`, `kite filters`, `kite projects`.
- Something already seen on this machine, instantly and without the network: `kite local 'words or KEY'`.

## Keep the output small

- Ask for the columns the task needs: `--fields key,status,assignee`, or add to the defaults with `--fields +labels,sprints`. A narrow list also makes the search itself faster.
- Descriptions are the costliest field: `-d plain` for one line, `-d none` to drop them; `--comments 3` for the latest three.
- When the result is data to process rather than read (more than ~30 issues, an export, input for a script), write it to a file: `--all -o issues.jsonl`. stdout then carries only `{path, count, total, preview}`; open the file with `jq` or code for the parts you need.
- JSON leaves empty fields out. A missing field is unset on that issue; `notOnSite` lists the fields this site does not have at all.
- TSV escapes tabs and newlines as `\t` and `\n`; use `-f json` or `-f ndjson` when a value's text must be exact.
- A list that was cut says so on stderr (`50 of 312 issues`); raise `--limit` or use `--all -o`.

## Change an issue

Say what you want in plain terms; kite works out the Jira details:

- `kite comment KEY 'Markdown text'`, or pipe a longer one: `... | kite comment KEY -`.
- `kite transition KEY 'In Review'` moves to a status by its name (or by the move's name). Closing fills the resolution with Done; `--set resolution=Duplicate` picks another.
- `kite assign KEY 'Priya Shah'|pshah|priya@corp.com|me|none`.
- `kite edit KEY --set field=value ...`: `labels+=x` adds, `labels-=x` removes, `labels=a,b` replaces; `priority=high`, `due=+3d`, `storyPoints=5`, `epic=KEY-1`, or any field by its name.

When a value is refused, the error lists what is allowed: the moves from the current status, the closest logins, the field's options. Use that list for the next try. To look before acting, `kite transition KEY` lists the moves and the fields they need, and `kite edit KEY` lists the fields you can change and their options.

Every change prints one JSON line: `{ok, changed, note, warning, issue}`. kite reads the issue back after sending, so `ok: true` means the change is on the issue. `changed` compares the issue read back with the issue before: `true` only if it now differs. Values the issue already holds are not sent (`note` names them); if all are held, nothing is sent and `changed` is `false`, so running a change twice is safe. Trust that result; there is no need to fetch the issue again.

`--dry-run` prints the requests and sends nothing. Use it when the user has not asked for that exact change. Writes are off until the user turns on Kite → Settings → Let kite change issues (or sets `KITE_WRITE=1`). On `writes_off`, show the dry run and ask the user to turn writes on.

## Speed

The site is often slow. `--max-age 10m` answers an issue from the cache when it is newer than that; `--offline` answers only from the cache. Use them when re-reading issues within a task.

## Errors

Errors are one JSON line on stderr: `{"error", "message", "hint"}`. Act on the exit code:

- 2 `usage`: fix the command; the message names the bad flag, field or value and what is allowed.
- 3 `not_found`: the key or filter does not exist, or this user cannot see it.
- 4 `not_signed_in` / `unauthorized` / `forbidden` / `keychain`: stop and tell the user to sign in under Kite → Settings, or to approve kite in the macOS keychain prompt.
- 5 `network` / `offline_miss` / `redirected`: for a read, retry with `--max-age 1h`, or use `kite local`. For a change, kite has already checked the issue, and the change is not on it; running the same command again is safe.
- 6 `writes_off` / `rejected` / `invalid_transition` / `invalid_user`: the change was refused and nothing changed. The hint says what Jira wants.
- 7 `unknown_outcome`: the site did not answer, and the issue could not be read back. Run `kite issue KEY` and check before you retry.
