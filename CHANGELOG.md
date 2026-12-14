# Changelog

## 0.9.0

- The window is a workspace. Tabs keep a steady width and fade their label instead of squeezing it, and show the issue's type, key and summary. A path bar under them leads back through the list, project, epic and parent. An issue opens beside the list it came from, so you can move down the list while reading.
- The issue lifts its status, assignee, priority, sprint and points under the summary. A filter above its fields finds one by name or value, and a box under the activity adds a comment (⌘↩ sends it).
- Drag a card across the sprint board to move it. When the move needs a resolution, Kite fills it; when it needs anything else, it says so and leaves the card where it was.
- The sidebar shows how many issues are in Your work and Recent, and ⌘\ slides it away with the page following, so the page gets the whole window.
- Your work, Recent, projects, filters and Settings are redrawn: grouped with counts, flat, in neutral grays, and darker in dark mode. ⌘K groups issues and commands, shows issues as their tabs do, and ⌘↩ opens one in a new tab.
- A new app icon, at the size of other apps in the Dock.

## 0.8.1

- Keys walk the issues: ↓ ↑ or J K choose an issue in a list and Return opens it; on the issue, J and K go to the next and previous issue of that list and Esc goes back to it. ⇧⌘] and ⇧⌘[, or ⌥⌘→ and ⌥⌘←, switch tabs, and a Go menu holds Back and Forward.
- Pages no longer slide in, and "Updating" floats over the page instead of pushing it down, so nothing moves as you click or refresh. A refreshed issue keeps the place you read it at.
- The issue's text sits in the middle of a wide window and uses up to about 1,000 points of it. A line Jira breaks mid-sentence, as text pasted from mail or an editor has, joins back into its paragraph.
- Active sprints are those holding issues assigned to you, the one holding most first and of two the newer; reported and watched issues count only when nothing is assigned. A followed board shows its newest active sprint.
- Projects holding most of your open issues come first in the sidebar, then those you opened lately. Settings lists the projects, boards and filters the sidebar shows first.

## 0.8.0

- The app runs on MyGo 1.0 (beta 9). Its screens are made once and only what changes updates, so an idle frame costs 40 to 200 times less than before, and a list or issue keeps its scroll position while it refreshes in the background.
- `changed` is true only when the issue read back differs from before. `kite edit` no longer sends values the issue already holds, such as a fix version it has: `note` names them, and when every value is held nothing is sent and `changed` is false. An edit Jira accepts but does not apply reports `changed: false` with a warning.

## 0.7.1

- JSON says what a missing field means without spending tokens on it. A list says once that a field left out of an issue is unset on it. A single issue or a change result lists the fields you named that are empty, under `unset`. `notOnSite` names fields the site does not have at all, such as story points on a site without them.

## 0.7.0

- kite changes only report failure when nothing changed. After each change it reads the issue back, so a change whose answer was lost on a slow site or proxy is reported as done. When the issue can't be read back either, kite exits 7 (`unknown_outcome`) and says to check the issue before retrying.
- Running a change twice is safe. A move to the status the issue is already in, an assign to the current assignee, and a comment identical to one added in the last 15 minutes all do nothing and report `changed: false`.
- Changes print one result: `{ok, changed, note, warning, issue}`.
- `kite transition` takes a status name as well as a move name, matched loosely, and fills the resolution with Done when closing. `kite assign` takes a full name or email as well as a login, and refuses to guess between people. `kite edit` types each value from the issue's edit screen (options, numbers, dates such as `+3d`, users), and `kite edit KEY` lists the fields you can change.
- Fixed:
  - A change answered with a redirect was silently re-sent as a read and reported as done.
  - An empty success labelled as a web page was reported as a failure.
  - Slow changes timed out after 40 seconds.
  - Comments starting with `-` or `@` were taken for flags or files.
  - Reads now retry when the site is busy.

## 0.6.0

- kite changes issues: `kite comment`, `kite transition`, `kite assign` and `kite edit --set field=value`. Comments and descriptions are written in Markdown. Each change prints the issue as it is now, and `--dry-run` prints the request without sending it. Changes are off until you turn on Settings → Let kite change issues.
- The kite skill for coding agents ships with the app. Install Command Line Tool… installs it for Claude Code, Codex and other agents, `kite skill` prints it, and Kite keeps installed copies up to date.

## 0.5.0

- `kite`, a command line for scripts and coding agents, ships inside the app. Kite → Install Command Line Tool… (or ⌘K) puts it on your PATH. It reads issues, searches, sprints, filters and the issues already on this machine, as Markdown, JSON, NDJSON or TSV, with only the fields asked for, or writes them to a file and prints a short summary. It signs in as the app does; macOS asks once whether it may read the token.
- `skills/kite` in the repository tells a coding agent how to use it.

## 0.4.0

- People show their Jira profile pictures: in lists, on board cards, on the issue page, in comments and on your account row. Each picture downloads once and is kept on this machine for a week. Jira's stock pictures still show initials.
- A sprint's goal shows above its board again, without following the board.

## 0.3.0

- Issue keys in descriptions and comments are links that open in Kite, as are links to this site's issues. Web links, such as Confluence pages, show under the linked issues.
- Text on the issue page can be selected and copied. The epic shows its summary, and its menu copies the key or the summary.
- The side panel's groups fold, and any field can be hidden from its menu or the button beside it. Kite remembers both.
- Active sprints are the sprints your issues are in, plus the active sprint of each board you follow in Settings, instead of every board's.
- A project's list has quick filters (assigned to me, reported by me, unassigned, open, in progress, current sprint, bugs, updated this week) and a component picker, remembered per project.

## 0.2.0

- Check for updates from the download button beside back and forward, the Kite menu, Settings, or ⌘K. Kite installs the update and relaunches.
- Choose which projects, boards and filters the sidebar lists, in Settings. Sprints load only for the boards you keep.
- Descriptions and comments render Jira's wiki markup: headings, lists, tables, code blocks, panels, links and mentions.
- The issue page shows the reporter, resolution, components, versions, due date, time tracking, story points, epic, sprint, parent, subtasks, linked issues and the site's custom fields, such as Requirement Status.
- Comments sit in their own Activity section, apart from the description.

## 0.1.0

- First release.
