# Changelog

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
