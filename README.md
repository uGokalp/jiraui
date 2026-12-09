# Kite

Kite is a native Jira Data Center client. It looks like the work you already do in Jira — your queue, a project, a sprint board, an issue — and it stays fast when the site is not.

Jira Data Center is often slow on an enterprise network, and the thing you opened usually has not changed. Kite reads a local index first, so a list you have seen comes back at once, and a list you have not still shows the issues already on this machine until the page arrives. Background refreshes leave one lane free, identical requests share one flight, and an unchanged response does not touch the screen.

It is a [MyGo](https://mygo.egoist.dev) app: native UI drawn on the GPU, no web view, no cgo. macOS is the first target (hidden title bar, traffic lights, menu bar, keychain, ⌘K). The same window runs on Linux and Windows.

## What you can do

- **Your work, projects, filters, active sprints.** The sidebar is the map. A sprint opens as columns.
- **Tabs**, each with its own back and forward history. ⌘T, ⌘W, ⌘1–9.
- **⌘K** searches issues already on this machine, then commands, and can search the site.
- **Pages** of a filter, back and forward, prefetched so the next page is usually already here.
- **An issue** opens from the row you already downloaded. Comments and the description are on the page; a refresh runs behind them.
- **The sample site** is signed in as Mira Chen, so the app is usable before you have a token.
- **Sidebar choices** in Settings keep the sidebar to the projects, boards and filters you use.
- **Updates** come from the download button beside back and forward, or Kite → Check for Updates.

Sprints come from the Jira Software agile API (`/rest/agile/1.0`). Everything else is REST API v2 (`/rest/api/2`), which is the Data Center API.

## Sign in

Settings, or ⌘,.

- **Site** is the address you open in a browser, including a context path (`https://jira.example.com/jira`).
- **Personal access token** is sent as `Authorization: Bearer`. Create one under Profile → Personal Access Tokens.
- **Username and password** is HTTP basic, for sites that still use it.
- **Company certificate** is an optional PEM file, added to the system roots when a proxy signs HTTPS.
- **Requests at once** is the lane count (default 4). One stays free for the page you are looking at.

The token is stored in the system keychain (macOS Keychain, libsecret, Windows Credential Manager). If the machine has no keychain, Kite writes it to a user-only file in the app data directory.

Set `KITE_HTTP1=1` if a proxy breaks HTTP/2.

## Shortcuts

| macOS | Linux, Windows | |
|---|---|---|
| ⌘K | Ctrl+K | Command palette |
| ⌘T / ⌘W | Ctrl+T / Ctrl+W | New tab / close tab |
| ⌘R | Ctrl+R | Refresh the page you are on |
| ⌘F | Ctrl+F | Focus search |
| ⌘\ | Ctrl+\ | Hide or show the sidebar |
| ⌘, | Ctrl+, | Settings |
| ⌘[ / ⌘], or swipe | Alt+Left / Alt+Right | Back / forward |
| ⌘1–9 | Ctrl+1–9 | Switch tab |
| ⇧⌘] / ⇧⌘[, ⌥⌘→ / ⌥⌘←, ⌃⇥ | Ctrl+Shift+] / Ctrl+Shift+[, Ctrl+Tab | Next / previous tab |
| ↓ ↑ or J K, then Return or O | same | In a list: choose an issue, open it |
| J / K, Esc | same | On an issue: next / previous issue of its list, back to the list |

Click an issue with ⌘ (Ctrl elsewhere) to open it in a new tab.

## Run it

Go 1.27.3 or later.

```sh
go test ./...
go tool mygo dev
```

`go tool mygo dev` builds a development app and restarts it as you edit. On macOS that app is **Kite Dev**, with its own data directory, so it does not touch an installed copy.

```sh
go tool mygo build
```

On a Mac this writes `build/darwin-arm64/Kite.app` and a disk image. From any machine:

```sh
go tool mygo build -platform darwin/universal,windows/amd64,linux/amd64
```

Data lives in the app's user directory (`~/Library/Application Support/Kite` on macOS, `~/.config/Kite` on Linux). The sample site and each real site have their own SQLite file.

`Simulate a Slow Site` in the command palette waits 800ms on the sample, so you can watch a refresh land on top of the page you already see.

## Command line

`kite` reads and changes the same site from a terminal, for scripts and coding agents. It uses the app's sign-in and cache, and prints only the fields you ask for.

Kite → Install Command Line Tool… (or ⌘K) links the copy inside the app into `/opt/homebrew/bin`, `/usr/local/bin` or `~/.local/bin`. From the source, `go install ./cmd/kite`.

```sh
kite mine
kite issue PLAT-128 --comments 3
kite search 'project = PLAT AND sprint in openSprints()' --fields key,status,assignee,storyPoints
kite sprint 42 --all -o sprint.jsonl     # writes the file, prints {path, count, total, preview}
kite local ledger                        # issues already on this machine, no network
kite schema                              # commands, flags and fields as JSON

kite comment PLAT-128 'Fixed in **worker.go**'          # Markdown, sent as wiki markup
kite transition PLAT-128 'In Review'                    # by move or status name; no name lists the moves
kite assign PLAT-128 'Priya Shah'                       # login, full name, email, me or none
kite edit PLAT-128 --set labels+=perf --set storyPoints=3 --dry-run
```

Issues print as Markdown, lists as TSV; `-f json` or `-f ndjson` for either. `--max-age 10m` answers an issue from the cache when it is that fresh, and `--offline` never asks the site. Errors are one JSON line on stderr, with exit codes 2 (usage), 3 (not found), 4 (not signed in), 5 (network), 6 (a change refused, nothing changed) and 7 (a change whose outcome is unknown). A change prints `{ok, changed, note, warning, issue}`; kite reads the issue back after sending, so `ok` means the change is there, and running a change twice does nothing the second time.

Changes are off until you turn on Settings → Let kite change issues, or set `KITE_WRITE=1` (`KITE_WRITE=0` turns them off whatever the setting says). The sample site always takes them. `--dry-run` prints the requests a change would send, and sends nothing.

kite reads the installed Kite's sign-in, or Kite Dev's when only that exists (`KITE_APP=dev` to choose). On macOS the keychain asks once whether kite may read the token. `KITE_SITE` and `KITE_TOKEN` sign in without the app. `--sample` uses the sample site.

kite carries a skill for coding agents that says when to use which command and how to keep output small. `kite skill` prints it; `kite skill install` writes it to `~/.claude/skills/kite`, and to `~/.codex/skills` and `~/.agents/skills` when those exist. Install Command Line Tool… installs it too, and Kite refreshes installed copies at launch, so they match the kite it ships. The text is `internal/skill/SKILL.md`.

## Extend it

The client (`internal/jira`) is the only package that knows URLs. The shelf (`internal/shelf`) stores bytes. A new screen is:

1. A method on `Client` that returns a typed value.
2. A `read` key and a fetch closure on `App`, which JSON-encodes that value into the shelf.
3. A route in `page`, and a command if it should be in ⌘K.

`GLOSSARY.md` is the shared language. `docs/adr/0001-shelf.md` is why the cache works this way.

Icons are [Lucide](https://lucide.dev) (ISC).

## License

MIT. The icons are [Lucide](https://lucide.dev), under the ISC license in `assets/icons/LICENSE`.
