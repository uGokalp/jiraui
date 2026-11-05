# The shelf shows the last copy and refreshes behind it

Jira Data Center is slow on an enterprise network, and the page you are looking at usually has not changed. Waiting for the response before drawing anything makes the app feel like the browser.

The shelf is the module in front of the site. `Read` returns the stored body on the calling goroutine and starts a refresh only when the copy is missing, older than asked, or forced. The screen keeps that body while the refresh runs. A 304, or a body that compares equal, moves the clock and leaves the copy alone.

Two things keep a click from waiting on prefetch:

- Identical keys share one in-flight fetch.
- Background refreshes may occupy every lane but one. The page on screen takes the reserved lane.

The shelf does not know about issues. It stores bytes, a validator, and a fetch time. The Jira client is the only thing that knows URLs. Callers seed an issue from a list row so opening it does not wait for a second round trip; the seed has no fetch time, so the issue still refreshes.

The store is a seam with two adapters. SQLite is the one the app opens. An in-memory store is the one tests use, and the one the app falls back to if the database cannot be opened. Both sit behind the same two methods.

The token is not part of the shelf. It goes in the system keychain, or in a user-only file when the machine has no keychain.
