package cardhistory

import (
	"encoding/json"
	"slices"
	"strings"
)

type Change struct {
	ID        int             `json:"id"`
	Path      []string        `json:"path"`
	Kind      string          `json:"kind"`
	Category  string          `json:"category"`
	Before    json.RawMessage `json:"before,omitempty"`
	After     json.RawMessage `json:"after,omitempty"`
	Current   json.RawMessage `json:"current,omitempty"`
	Conflict  bool            `json:"conflict,omitempty"`
	Blocked   bool            `json:"blocked,omitempty"`
	Inherited int             `json:"inherited,omitempty"`
	Context   string          `json:"context,omitempty"`
}

type Comparison struct {
	Changes []Change `json:"changes"`
	Before  Document `json:"before"`
	After   Document `json:"after"`
}

type comparison struct {
	before, after, live any
	changes             []Change
}

func prepare(before, after, live Document, cross bool) *comparison {
	c := &comparison{before: tree(map[string]any(before), ""), after: tree(map[string]any(after), ""), live: tree(map[string]any(live), ""), changes: []Change{}}
	align(c.before, c.after, cross)
	align(c.before, c.live, false)
	c.walk(nil, c.before, c.after)
	return c
}

func Compare(before, after Document, cross bool) Comparison {
	c := prepare(before, after, before, cross)
	return Comparison{c.changes, before, after}
}

func child(p []string, k string) []string { return append(slices.Clone(p), k) }

func category(path []string, kind string) string {
	k := path[len(path)-1]
	if slices.Contains(path, "cover") {
		return "cover"
	}
	if strings.Contains(strings.ToLower(k), "icon") {
		return "icons"
	}
	if k == "overlayLabel" {
		return "labels"
	}
	if k == "title" && slices.Contains(path, "tracks") {
		return "track_names"
	}
	if k == "title" && slices.Contains(path, "chapters") {
		return "chapter_names"
	}
	if k == audioField {
		return "audio"
	}
	if kind == "move" {
		return "order"
	}
	if len(path) > 1 {
		switch path[len(path)-2] {
		case "chapters":
			return "chapters"
		case "tracks":
			return "tracks"
		}
	}
	if k == "description" || k == "title" {
		return k
	}
	return "other"
}

func (c *comparison) walk(path []string, a, b any) {
	if same(a, b) {
		return
	}
	if len(path) > 0 && path[len(path)-1] == "cover" {
		c.add(path, "field", a, b)
		return
	}
	x, xok := a.(map[string]any)
	y, yok := b.(map[string]any)
	_, noA := a.(missing)
	_, noB := b.(missing)
	if xok && yok || xok && noB || yok && noA {
		if len(x) == 0 && len(y) == 0 {
			c.add(path, "field", a, b)
			return
		}
		c.walkFields(path, x, y)
		return
	}
	ar, ao := a.(*rows)
	br, bo := b.(*rows)
	if ao && bo {
		c.walkRows(path, ar, br)
		return
	}
	c.add(path, "field", a, b)
}

func (c *comparison) walkFields(path []string, x, y map[string]any) {
	for _, k := range sortedFields(x, y) {
		av, ok := x[k]
		if !ok {
			av = missing{}
		}
		bv, ok := y[k]
		if !ok {
			bv = missing{}
		}
		c.walk(child(path, k), av, bv)
	}
}

func (c *comparison) walkRows(path []string, a, b *rows) {
	stable := stationary(a, b)
	for _, k := range a.order {
		if b.items[k] == nil {
			c.add(child(path, k), "remove", a.items[k], missing{})
		}
	}
	for i, k := range b.order {
		p := child(path, k)
		if a.items[k] == nil {
			c.add(p, "add", missing{}, b.items[k])
			continue
		}
		if !stable[k] {
			c.add(p, "move", slices.Index(a.order, k)+1, i+1)
		}
		c.walk(p, a.items[k], b.items[k])
	}
}

func (c *comparison) add(path []string, kind string, a, b any) {
	if len(path) == 0 {
		return
	}
	entry := Change{ID: len(c.changes), Path: path, Kind: kind, Category: category(path, kind), Before: value(a), After: value(b)}
	live := changeValue(c.live, path, kind)
	entry.Current = value(live)
	entry.Conflict = !same(live, a) && !same(live, b)
	c.rowContext(&entry)
	if entry.Category == "icons" {
		entry.Inherited = c.inherited(path)
	}
	c.changes = append(c.changes, entry)
}

func (c *comparison) rowContext(entry *Change) {
	path := entry.Path
	for i, k := range path {
		if (k != "chapters" && k != "tracks") || i+1 >= len(path) {
			continue
		}
		p := path[:i+2]
		row, _ := at(c.after, p).(map[string]any)
		if row == nil {
			row, _ = at(c.before, p).(map[string]any)
		}
		if title, _ := row["title"].(string); title != "" {
			entry.Context = title
		}
		if _, gone := at(c.live, p).(missing); gone && (len(p) < len(path) || entry.Kind == "move") {
			entry.Blocked = true
		}
	}
}

func (c *comparison) inherited(path []string) int {
	i := slices.Index(path, "chapters")
	if i < 0 || i+1 >= len(path) || slices.Contains(path, "tracks") {
		return 0
	}
	list, _ := at(c.live, child(path[:i+2], "tracks")).(*rows)
	if list == nil {
		return 0
	}
	count := 0
	for _, tr := range list.items {
		v := at(tr, []string{"display", path[len(path)-1]})
		if _, empty := v.(missing); empty || v == "" {
			count++
		}
	}
	return count
}

func changeValue(root any, path []string, kind string) any {
	if kind != "move" {
		return at(root, path)
	}
	r, ok := at(root, path[:len(path)-1]).(*rows)
	if !ok {
		return 0
	}
	return slices.Index(r.order, path[len(path)-1]) + 1
}
