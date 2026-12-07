package jira

import (
	"strings"
	"sync"
	"time"
)

// seed is one issue on the sample site, plus the sprint it sits in.
type seed struct {
	Issue
	Sprint int
}

var (
	sampleSeedsOnce sync.Once
	sampleMu        sync.RWMutex
	cachedSeeds     []seed
	cachedSeedByKey map[string]seed
)

func sampleSeeds() []seed {
	sampleSeedsOnce.Do(initSampleSeeds)
	sampleMu.RLock()
	defer sampleMu.RUnlock()
	return cachedSeeds
}

func sampleSeedByKey(key string) (seed, bool) {
	sampleSeedsOnce.Do(initSampleSeeds)
	sampleMu.RLock()
	defer sampleMu.RUnlock()
	s, ok := cachedSeedByKey[strings.ToUpper(key)]
	return s, ok
}

// editSeed changes one sample issue. Readers keep the copy they hold, so
// fn must give the issue new slices rather than change the old ones.
func editSeed(key string, fn func(*seed) error) (bool, error) {
	sampleSeedsOnce.Do(initSampleSeeds)
	sampleMu.Lock()
	defer sampleMu.Unlock()
	key = strings.ToUpper(key)
	for i, s := range cachedSeeds {
		if strings.ToUpper(s.Key) != key {
			continue
		}
		if err := fn(&s); err != nil {
			return true, err
		}
		s.Updated = time.Now().UTC().Truncate(time.Second)
		seeds := append([]seed(nil), cachedSeeds...)
		seeds[i] = s
		byKey := make(map[string]seed, len(seeds))
		for _, t := range seeds {
			byKey[strings.ToUpper(t.Key)] = t
		}
		cachedSeeds, cachedSeedByKey = seeds, byKey
		return true, nil
	}
	return false, nil
}

// ResetSample undoes every change made to the sample site.
func ResetSample() {
	sampleSeedsOnce.Do(initSampleSeeds)
	sampleMu.Lock()
	defer sampleMu.Unlock()
	initSampleSeeds()
}

func initSampleSeeds() {
	base := time.Date(2026, 11, 4, 15, 0, 0, 0, time.UTC)
	type row struct {
		key, summary, status, cat, typ, pri, who, name, project, pname string
		sprint                                                         int
	}
	rows := []row{
		{"PLAT-128", "Pay invoice export stalls on large ledgers", "In Progress", "indeterminate", "Story", "High", "mchen", "Mira Chen", "PLAT", "Platform Core", 42},
		{"PLAT-131", "Webhook retries drop the third attempt", "To Do", "new", "Bug", "Highest", "mchen", "Mira Chen", "PLAT", "Platform Core", 42},
		{"PLAT-141", "Avatar initials collide for similar names", "In Progress", "indeterminate", "Bug", "High", "soko", "Sam Okonkwo", "PLAT", "Platform Core", 42},
		{"PLAT-119", "Add an index on issue history updates", "In Review", "indeterminate", "Task", "Medium", "oblake", "Owen Blake", "PLAT", "Platform Core", 42},
		{"PLAT-136", "Prefetch the next page of a filter", "To Do", "new", "Task", "Medium", "mchen", "Mira Chen", "PLAT", "Platform Core", 42},
		{"PLAT-140", "Empty sprint should explain itself", "To Do", "new", "Story", "Low", "jade", "Jonah Adeyemi", "PLAT", "Platform Core", 42},
		{"PLAT-150", "Board columns remember their order", "In Progress", "indeterminate", "Story", "Medium", "pshah", "Priya Shah", "PLAT", "Platform Core", 42},
		{"PLAT-151", "Search misses an issue key typed in lowercase", "To Do", "new", "Bug", "Medium", "mchen", "Mira Chen", "PLAT", "Platform Core", 42},
		{"PLAT-152", "Status lozenge contrast in dark mode", "In Review", "indeterminate", "Story", "High", "oblake", "Owen Blake", "PLAT", "Platform Core", 42},
		{"PLAT-153", "Sidebar keeps the last project", "Done", "done", "Task", "Low", "pshah", "Priya Shah", "PLAT", "Platform Core", 42},
		{"PLAT-154", "Show the sprint goal above the board", "To Do", "new", "Story", "Medium", "soko", "Sam Okonkwo", "PLAT", "Platform Core", 42},
		{"PLAT-155", "Comment draft survives switching tabs", "In Progress", "indeterminate", "Bug", "Low", "jade", "Jonah Adeyemi", "PLAT", "Platform Core", 42},
		{"PLAT-156", "Backlog rank drifts after a bulk move", "To Do", "new", "Task", "High", "mchen", "Mira Chen", "PLAT", "Platform Core", 0},
		{"PLAT-157", "Link a deploy to the issues it ships", "In Review", "indeterminate", "Story", "Medium", "pshah", "Priya Shah", "PLAT", "Platform Core", 42},
		{"PLAT-158", "Search pagination skipped the last page", "Done", "done", "Bug", "Medium", "oblake", "Owen Blake", "PLAT", "Platform Core", 41},
		{"PLAT-159", "Zeta export checksum mismatch", "To Do", "new", "Bug", "High", "soko", "Sam Okonkwo", "PLAT", "Platform Core", 42},
		{"PLAT-160", "Cache a 304 instead of parsing it again", "Done", "done", "Story", "Medium", "mchen", "Mira Chen", "PLAT", "Platform Core", 41},
		{"PLAT-161", "Keyboard shortcut card on the empty screen", "To Do", "new", "Task", "Low", "jade", "Jonah Adeyemi", "PLAT", "Platform Core", 42},
		{"PLAT-162", "Project icon color is stable per key", "In Progress", "indeterminate", "Task", "Low", "pshah", "Priya Shah", "PLAT", "Platform Core", 42},
		{"PLAT-163", "Don't blank the board when Jira is slow", "In Review", "indeterminate", "Story", "Highest", "mchen", "Mira Chen", "PLAT", "Platform Core", 42},
		{"PLAT-164", "Copy the issue link from the header", "Done", "done", "Task", "Low", "soko", "Sam Okonkwo", "PLAT", "Platform Core", 41},
		{"PLAT-165", "Filter chips for priority on a board", "To Do", "new", "Story", "Medium", "oblake", "Owen Blake", "PLAT", "Platform Core", 0},
		{"PLAT-166", "Mention autocomplete in a comment", "To Do", "new", "Story", "Low", "jade", "Jonah Adeyemi", "PLAT", "Platform Core", 42},
		{"PLAT-167", "Nightly audit trail for permission changes", "Done", "done", "Task", "Medium", "pshah", "Priya Shah", "PLAT", "Platform Core", 41},
		{"BILL-20", "Tax lines double on credit notes", "In Progress", "indeterminate", "Story", "High", "mchen", "Mira Chen", "BILL", "Billing", 12},
		{"BILL-18", "CSV export quotes commas wrong", "To Do", "new", "Bug", "Medium", "jade", "Jonah Adeyemi", "BILL", "Billing", 12},
		{"BILL-14", "Show the invoice key in the tab", "Done", "done", "Story", "Low", "soko", "Sam Okonkwo", "BILL", "Billing", 11},
		{"BILL-22", "Nightly reconciliation log", "In Review", "indeterminate", "Task", "Medium", "pshah", "Priya Shah", "BILL", "Billing", 12},
		{"BILL-23", "Currency rounding on partial refunds", "To Do", "new", "Bug", "High", "oblake", "Owen Blake", "BILL", "Billing", 12},
		{"BILL-24", "Statement PDF skips the last row", "In Progress", "indeterminate", "Bug", "Highest", "soko", "Sam Okonkwo", "BILL", "Billing", 12},
		{"BILL-25", "Dunning emails go out twice", "To Do", "new", "Bug", "High", "mchen", "Mira Chen", "BILL", "Billing", 12},
		{"BILL-26", "Archive closed invoices after a year", "Done", "done", "Task", "Low", "pshah", "Priya Shah", "BILL", "Billing", 11},
		{"PLAT-100", "Ledger exports you can trust", "In Progress", "indeterminate", "Epic", "High", "oblake", "Owen Blake", "PLAT", "Platform Core", 0},
	}
	out := make([]seed, len(rows))
	for i, r := range rows {
		iss := Issue{
			ID: strconvID(10000 + i), Key: r.key, Summary: r.summary, Type: r.typ,
			Status: r.status, StatusCategory: r.cat, Priority: r.pri,
			Assignee: r.who, AssigneeName: r.name, Reporter: "Owen Blake",
			ProjectKey: r.project, ProjectName: r.pname,
			Created:     base.Add(-time.Duration(40+i) * 24 * time.Hour),
			Updated:     base.Add(-time.Duration(i) * time.Hour),
			Description: r.summary + ".",
		}
		out[i] = seed{Issue: iss, Sprint: r.sprint}
	}
	out[0].Description = `The ledger export runs for a few minutes, then the worker disappears and the file is left half written. On a small ledger it finishes. On the *October ledger* it dies after the tax lines, with nothing useful in the log.

h3. Steps to reproduce
# Open *Billing → Exports* and pick the October ledger.
# Start a full export with {{format=csv}}.
# Wait about four minutes.

h3. What we know
* The same job from a laptop on the office network is fine.
* The timeout on the far side of the proxy is the likely cause.
** It closes idle connections after 240 seconds.

||Ledger||Rows||Result||
|September|41,200|(/) finishes|
|October|118,900|(x) stalls after tax lines|

{code:go}
if err := w.Flush(); err != nil {
	return fmt.Errorf("export: %w", err)
}
{code}

{note}Keep the last finished file on screen while a retry runs, and surface the worker's last line.{note}

Blocked by PLAT-131 until the retries are fixed.`
	out[0].Labels = []string{"export", "perf"}
	out[0].Comments = []Comment{
		{ID: "1", Author: "Owen Blake", Body: "I can reproduce it with the October ledger. The worker log ends mid-line:\n{noformat}2026-11-04 14:02:11 export: wrote tax lines (118900 rows){noformat}", Created: base.Add(-2 * time.Hour)},
		{ID: "2", Author: "Mira Chen", Body: "Leaving the previous file in place until the new one is complete. [~oblake] can you check the proxy's idle timeout? The screen should _not_ go blank while it retries.", Created: base.Add(-30 * time.Minute)},
	}
	out[0].Components = []string{"Exports", "Workers"}
	out[0].FixVersions = []string{"2.4"}
	out[0].Due = time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)
	out[0].Estimate, out[0].Remaining, out[0].Spent = "2d", "1d 2h", "6h"
	out[0].EstimateSec, out[0].SpentSec = 57600, 21600
	out[0].StoryPoints = "5"
	out[0].EpicKey = "PLAT-100"
	out[0].Links = []IssueLink{
		{Relation: "is blocked by", IssueRef: IssueRef{Key: "PLAT-131"}},
		{Relation: "relates to", IssueRef: IssueRef{Key: "PLAT-163"}},
	}
	out[0].Extra = []Field{{Name: "Requirement Status", Value: "NOK"}, {Name: "Team", Value: "Payments"}}
	out[len(out)-1].EpicName = "Ledger exports"
	out[len(out)-1].Description = "Every export finishes or says why it did not."
	out[0].CommentTotal = 2
	out[24].Description = "A credit note with two tax rates writes each rate twice on the PDF and in the CSV. The totals in the database are right."
	out[24].Comments = []Comment{
		{ID: "9", Author: "Priya Shah", Body: "The second write happens in the tax summary pass. I'll add a fixture with two rates.", Created: base.Add(-5 * time.Hour)},
	}
	out[24].CommentTotal = 1
	cachedSeeds = out
	cachedSeedByKey = make(map[string]seed, len(out))
	for _, s := range out {
		cachedSeedByKey[strings.ToUpper(s.Key)] = s
	}
}

func strconvID(n int) string {
	return itoa(n)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [16]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}
