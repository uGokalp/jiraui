package main

import (
	"encoding/json"
	"reflect"
	"strings"
	"time"
)

// decoded turns a value into the shape JSON gives it, so an edit kite
// builds and a field the site sends compare alike.
func decoded(v any) any {
	var raw []byte
	switch x := v.(type) {
	case json.RawMessage:
		raw = x
	default:
		raw, _ = json.Marshal(v)
	}
	var out any
	if len(raw) == 0 || json.Unmarshal(raw, &out) != nil {
		return nil
	}
	return out
}

func blank(v any) bool {
	switch x := v.(type) {
	case nil:
		return true
	case string:
		return strings.TrimSpace(x) == ""
	case []any:
		return len(x) == 0
	}
	return false
}

// holds reports whether a field the site sent already has the value an
// edit would give it. Values it cannot judge count as not held.
func holds(have, want any) bool {
	if blank(want) {
		return blank(have)
	}
	switch w := want.(type) {
	case string:
		h, ok := have.(string)
		if !ok {
			return false
		}
		if sameText(strings.ReplaceAll(h, "\r\n", "\n"), w) {
			return true
		}
		ht, err1 := time.Parse("2006-01-02T15:04:05.000-0700", h)
		wt, err2 := time.Parse("2006-01-02T15:04:05.000-0700", w)
		return err1 == nil && err2 == nil && ht.Equal(wt)
	case float64:
		h, ok := have.(float64)
		return ok && h == w
	case bool:
		h, ok := have.(bool)
		return ok && h == w
	case map[string]any:
		h, ok := have.(map[string]any)
		if !ok {
			return false
		}
		for k, wv := range w {
			ws, ok1 := wv.(string)
			hs, ok2 := h[k].(string)
			if ok1 && ok2 {
				if !strings.EqualFold(strings.TrimSpace(hs), strings.TrimSpace(ws)) {
					return false
				}
				continue
			}
			if !holds(h[k], wv) {
				return false
			}
		}
		return true
	case []any:
		h, ok := have.([]any)
		if !ok || len(h) != len(w) {
			return false
		}
		for _, wv := range w {
			if !contains(h, wv) {
				return false
			}
		}
		return true
	}
	return false
}

func contains(list []any, want any) bool {
	for _, v := range list {
		if holds(v, want) {
			return true
		}
	}
	return false
}

// differs reports whether a field reads differently after a change.
func differs(before, after json.RawMessage) bool {
	b, a := decoded(before), decoded(after)
	if blank(b) && blank(a) {
		return false
	}
	return !reflect.DeepEqual(b, a)
}
