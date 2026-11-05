# Glossary

Shared names for this app. Use them in code, issues, and docs.

**Site.** One Jira Data Center (or Server) instance: its address and how you sign in. The sample site is a site that lives in the process.

**Shelf.** The local cache in front of a site. A read returns the stored copy immediately, then refreshes it when the copy is older than asked. Identical reads share one request.

**Lane.** A slot for one request that is allowed to be in flight. Background refreshes may use every lane but one, so the page on screen is not queued behind prefetch.

**Page.** One window of a search or a sprint: a start, a limit, a total, and the issues in that window.

**Query.** The JQL that fills a page, plus the filters that built it.

**Catalog.** The issue index built from pages the shelf has already stored. The command palette searches it without waiting on the network.

**Issue.** One Jira issue, reduced to what the app shows.

**Board.** A Jira Software board. Sprints are not part of REST API v2; they come from the agile API that ships with Jira Software on Data Center.

**Sprint.** A sprint on a board. The board view groups its issues into columns by status.

**Tab.** One stack of pages, with its own back and forward history. The window shows one tab at a time.

**Refresh.** A fetch that replaces a shelf entry without clearing the screen. A forced refresh is the one the Refresh command asks for.
