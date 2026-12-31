package cardhistory

import (
	"encoding/json"
	"reflect"
	"slices"
	"sort"
	"strings"
)

// Ordered card rows keep their provider keys as data. Logical keys are only used
// while comparing, so a renamed chapter remains one item when it moves.
type rows struct {
	order []string
	items map[string]any
}

type asset map[string]any

const audioField = "\x00audio"

func isMediaField(k string) bool {
	switch k {
	case "trackUrl", "format", "channels", "duration", "fileSize", "type":
		return true
	}
	return false
}

func tree(v any, field string) any {
	switch x := v.(type) {
	case map[string]any:
		return treeObject(x, field)
	case []any:
		if field != "chapters" && field != "tracks" {
			return v
		}
		r := &rows{items: map[string]any{}}
		for _, row := range x {
			m, ok := row.(map[string]any)
			key, _ := m["key"].(string)
			if !ok || key == "" || r.items[key] != nil {
				return v
			}
			r.order = append(r.order, key)
			r.items[key] = tree(m, strings.TrimSuffix(field, "s"))
		}
		return r
	default:
		return v
	}
}

func treeObject(x map[string]any, field string) map[string]any {
	m := map[string]any{}
	a := asset{}
	for k, val := range x {
		if field == "track" && isMediaField(k) {
			a[k] = val
			continue
		}
		m[k] = tree(val, k)
	}
	if len(a) > 0 {
		m[audioField] = a
	}
	return m
}

func plain(v any) any {
	switch x := v.(type) {
	case *rows:
		a := make([]any, 0, len(x.order))
		for _, k := range x.order {
			a = append(a, plain(x.items[k]))
		}
		return a
	case map[string]any:
		m := map[string]any{}
		for k, val := range x {
			if a, ok := val.(asset); ok {
				for f, b := range a {
					m[f] = b
				}
				continue
			}
			m[k] = plain(val)
		}
		return m
	default:
		return v
	}
}

func value(v any) json.RawMessage {
	if _, ok := v.(missing); ok {
		return nil
	}
	b, _ := json.Marshal(plain(v))
	return b
}

type missing struct{}

func same(a, b any) bool { return reflect.DeepEqual(a, b) }

func at(root any, path []string) any {
	for _, k := range path {
		switch p := root.(type) {
		case map[string]any:
			var ok bool
			root, ok = p[k]
			if !ok {
				return missing{}
			}
		case *rows:
			var ok bool
			root, ok = p.items[k]
			if !ok {
				return missing{}
			}
		default:
			return missing{}
		}
	}
	return root
}

func ref(v any) string {
	m, _ := v.(map[string]any)
	if media, ok := m[audioField].(asset); ok {
		url, _ := media["trackUrl"].(string)
		return url
	}
	r, ok := m["tracks"].(*rows)
	if !ok || len(r.order) == 0 {
		return ""
	}
	var refs []string
	for _, k := range r.order {
		s := ref(r.items[k])
		if s == "" {
			return ""
		}
		refs = append(refs, s)
	}
	raw, _ := json.Marshal(refs)
	return string(raw)
}

func uniqueRefs(r *rows) map[string]string {
	found := map[string]string{}
	for k, v := range r.items {
		s := ref(v)
		if _, seen := found[s]; seen {
			found[s] = ""
		} else {
			found[s] = k
		}
	}
	delete(found, "")
	return found
}

// align gives a matching audio reference a common identity only when it is unique on
// both sides. Unmatched rows on separate cards cannot match by coincidental track numbers.
func align(base, other any, cross bool) {
	switch a := base.(type) {
	case map[string]any:
		b, _ := other.(map[string]any)
		for k, v := range a {
			align(v, b[k], cross)
		}
	case *rows:
		b, ok := other.(*rows)
		if !ok {
			return
		}
		alignRows(a, b, cross)
	}
}

func alignRows(a, b *rows, cross bool) {
	as, bs := uniqueRefs(a), uniqueRefs(b)
	newItems := map[string]any{}
	for i, key := range b.order {
		v := b.items[key]
		target := key
		if cross || a.items[key] == nil {
			signature := ref(v)
			k := as[signature]
			switch {
			case k != "" && bs[signature] == key && (cross || b.items[k] == nil):
				target = k
			case cross:
				target = "\x00other:" + key
			}
		}
		newItems[target] = v
		b.order[i] = target
		align(a.items[target], v, cross)
	}
	b.items = newItems
}

func sortedFields(a, b map[string]any) []string {
	keys := make([]string, 0, len(a)+len(b))
	for k := range a {
		keys = append(keys, k)
	}
	for k := range b {
		if _, ok := a[k]; !ok {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	return keys
}

// stationary returns a longest ordered subsequence. Inserting a chapter therefore
// produces one addition, and moving the last chapter to the front produces one move.
func stationary(a, b *rows) map[string]bool {
	pos := map[string]int{}
	for i, k := range a.order {
		pos[k] = i
	}
	var tails, indices, previous []int
	var keys []string
	for _, k := range b.order {
		p, ok := pos[k]
		if !ok {
			continue
		}
		i, _ := slices.BinarySearch(tails, p)
		parent := -1
		if i > 0 {
			parent = indices[i-1]
		}
		previous = append(previous, parent)
		keys = append(keys, k)
		idx := len(keys) - 1
		if i == len(tails) {
			tails = append(tails, p)
			indices = append(indices, idx)
		} else {
			tails[i] = p
			indices[i] = idx
		}
	}
	kept := map[string]bool{}
	if len(indices) > 0 {
		for i := indices[len(indices)-1]; i >= 0; i = previous[i] {
			kept[keys[i]] = true
		}
	}
	return kept
}
