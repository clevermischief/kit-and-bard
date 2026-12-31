package cardhistory

import (
	"bytes"
	"errors"
	"slices"
)

var ErrSelection = errors.New("invalid or unresolved revision selection")

type Selection struct {
	From            int64  `json:"from"`    // the historical value to restore
	Against         int64  `json:"against"` // the edition it was compared with
	Whole           bool   `json:"whole"`
	Changes         []int  `json:"changes"`
	Expected        string `json:"expected"` // digest of the live card seen in the preview
	AcceptConflicts bool   `json:"accept_conflicts"`
}

type Preview struct {
	Changes  []Change `json:"changes"`
	Expected string   `json:"expected"`
	Body     Document `json:"-"`
}

func PreviewRestore(before, desired, current Document, s Selection) (Preview, error) {
	raw, err := Encode(current)
	if err != nil {
		return Preview{}, err
	}
	result := Preview{Expected: Digest(raw)}
	if s.Whole {
		result.Changes = wholeChanges(before, desired, current)
		result.Body = desired
		return result, nil
	}
	c := prepare(before, desired, current, false)
	selected := map[int]bool{}
	for _, i := range s.Changes {
		if selected[i] || i < 0 || i >= len(c.changes) {
			return Preview{}, ErrSelection
		}
		selected[i] = true
	}
	if len(selected) == 0 {
		return Preview{}, ErrSelection
	}
	if err := c.applySelected(&result, selected); err != nil {
		return Preview{}, err
	}
	result.Body = plain(c.live).(map[string]any)
	return result, nil
}

func (c *comparison) applySelected(result *Preview, selected map[int]bool) error {
	for _, ch := range c.changes {
		if !selected[ch.ID] {
			continue
		}
		result.Changes = append(result.Changes, ch)
		if ch.Blocked {
			continue
		}
		if ch.Kind == "move" || ch.Kind == "add" {
			continue
		}
		if err := c.apply(ch); err != nil {
			return err
		}
	}
	return c.placeSelected(result.Changes)
}

func (c *comparison) placeSelected(changes []Change) error {
	// Place from right to left, using the next surviving target row as an anchor.
	for _, ch := range slices.Backward(changes) {
		if !ch.Blocked && (ch.Kind == "move" || ch.Kind == "add") {
			if err := c.place(ch); err != nil {
				return err
			}
		}
	}
	return nil
}

func (c *comparison) apply(ch Change) error {
	p := ch.Path
	k := p[len(p)-1]
	if ch.Kind == "remove" {
		r, ok := at(c.live, p[:len(p)-1]).(*rows)
		if !ok {
			return ErrSelection
		}
		delete(r.items, k)
		r.order = slices.DeleteFunc(r.order, func(s string) bool { return s == k })
		return nil
	}
	parent := c.live
	for _, part := range p[:len(p)-1] {
		switch m := parent.(type) {
		case map[string]any:
			if _, ok := m[part]; !ok {
				m[part] = map[string]any{}
			}
			parent = m[part]
		case *rows:
			parent = m.items[part]
		default:
			return ErrSelection
		}
	}
	m, ok := parent.(map[string]any)
	if !ok {
		return ErrSelection
	}
	val := at(c.after, p)
	if _, absent := val.(missing); absent {
		delete(m, k)
		c.pruneAbsentParents(p[:len(p)-1])
	} else {
		m[k] = val
	}
	return nil
}

// If removing a field empties an object that was absent in the chosen edition,
// remove that container too. A sibling added independently keeps the object alive.
func (c *comparison) pruneAbsentParents(path []string) {
	for len(path) > 0 {
		current, ok := at(c.live, path).(map[string]any)
		_, absent := at(c.after, path).(missing)
		if !ok || len(current) > 0 || !absent {
			return
		}
		parent := path[:len(path)-1]
		m, ok := at(c.live, parent).(map[string]any)
		if !ok {
			return
		}
		delete(m, path[len(path)-1])
		path = parent
	}
}

func (c *comparison) place(ch Change) error {
	p := ch.Path
	k := p[len(p)-1]
	parent := p[:len(p)-1]
	target, ok := at(c.after, parent).(*rows)
	if !ok {
		return ErrSelection
	}
	live, ok := at(c.live, parent).(*rows)
	if !ok {
		return ErrSelection
	}
	if ch.Kind == "add" {
		live.items[k] = target.items[k]
	}
	if live.items[k] == nil {
		return ErrSelection
	}
	live.order = slices.DeleteFunc(live.order, func(s string) bool { return s == k })
	pos := len(live.order)
	for _, other := range target.order[slices.Index(target.order, k)+1:] {
		if idx := slices.Index(live.order, other); idx >= 0 {
			pos = idx
			break
		}
	}
	live.order = slices.Insert(live.order, pos, k)
	return nil
}

// A full restore also reveals independently changed fields outside the historical diff.
func wholeChanges(base, desired, current Document) []Change {
	c := prepare(current, desired, current, false)
	starting := tree(map[string]any(base), "")
	align(c.before, starting, false)
	for i, ch := range c.changes {
		c.changes[i].Current = ch.Before
		previous := value(changeValue(starting, ch.Path, ch.Kind))
		c.changes[i].Before = previous
		c.changes[i].Conflict = !bytes.Equal(previous, ch.Before)
		c.changes[i].Blocked = false
	}
	return c.changes
}
