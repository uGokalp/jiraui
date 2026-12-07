package main

import (
	"slices"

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
