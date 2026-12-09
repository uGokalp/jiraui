package main

import (
	"cmp"
	"slices"
	"strings"

	"kite/internal/site"
)

// siteID names the site whose sidebar choices apply.
func (a *App) siteID() string {
	if a.sample || a.baseURL == "" {
		return "sample"
	}
	return site.File(a.baseURL)
}

func (a *App) hiddenNow() hiddenItems {
	return a.hidden[a.siteID()]
}

func (a *App) setHidden(h hiddenItems) {
	if a.hidden == nil {
		a.hidden = map[string]hiddenItems{}
	}
	if len(h.Projects) == 0 && len(h.Filters) == 0 && len(h.Follow) == 0 {
		delete(a.hidden, a.siteID())
	} else {
		a.hidden[a.siteID()] = h
	}
	a.hiddenRev++
	a.save()
}

func (a *App) projectHidden(key string) bool { return slices.Contains(a.hiddenNow().Projects, key) }
func (a *App) boardFollowed(id int) bool     { return slices.Contains(a.hiddenNow().Follow, id) }
func (a *App) filterHidden(id string) bool   { return slices.Contains(a.hiddenNow().Filters, id) }

func toggled[T comparable](list []T, v T, hide bool) []T {
	i := slices.Index(list, v)
	switch {
	case hide && i < 0:
		return append(slices.Clone(list), v)
	case !hide && i >= 0:
		return slices.Delete(slices.Clone(list), i, i+1)
	}
	return list
}

// workJQL is Your work: the user's open issues, last changed first.
const workJQL = "assignee = currentUser() AND resolution = Unresolved ORDER BY updated DESC"

// projectRanks orders the projects in use: first those holding most of
// the user's open issues, which changes seldom, so the sidebar does not
// reorder at every click; then those of the issues opened lately, most
// recent first. Projects in neither have no rank.
func (a *App) projectRanks() map[string]int {
	project := func(key string) string {
		p, _, _ := strings.Cut(key, "-")
		return p
	}
	work, _ := a.loadSearchCached(workJQL, 1, false, false)
	count := map[string]int{}
	var order []string
	for _, iss := range work.page.Issues {
		p := project(iss.Key)
		if count[p] == 0 {
			order = append(order, p)
		}
		count[p]++
	}
	slices.SortStableFunc(order, func(x, y string) int { return count[y] - count[x] })
	for _, key := range a.recent {
		if p := project(key); p != "" && !slices.Contains(order, p) {
			order = append(order, p)
		}
	}
	ranks := make(map[string]int, len(order))
	for i, p := range order {
		ranks[p] = i
	}
	return ranks
}

// byRank sorts items as ranks has them, those without a rank after, in
// the order they came.
func byRank[T any](items []T, ranks map[string]int, key func(T) string) {
	slices.SortStableFunc(items, func(x, y T) int {
		rx, okx := ranks[key(x)]
		ry, oky := ranks[key(y)]
		switch {
		case okx && oky:
			return cmp.Compare(rx, ry)
		case okx:
			return -1
		case oky:
			return 1
		}
		return 0
	})
}
