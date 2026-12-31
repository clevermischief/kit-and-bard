package listening

import (
	"slices"
	"strings"
	"time"

	"kitandbard/internal/history"
)

// PassLength is how long chapters heard count toward one finish.
const PassLength = 30 * 24 * time.Hour

// Chapter is one chapter of a card as the Library holds it. Seconds is 0 when unknown, as
// for a streamed chapter, which then needs 30 seconds like any other.
type Chapter struct {
	Key     string
	Seconds int64
}

// Finish is one time a card was finished. Ticked names the chapters heard by then, the one
// that completed it last; RowStart is the start of the History row it happened in.
type Finish struct {
	Scope    string // "" for everyone, else a player ID
	CardID   string
	At       int64
	RowStart int64
	Chapters int64
	Ticked   []string
}

// need is the play that ticks a chapter: 30 seconds, or four fifths of a shorter chapter.
func (c Chapter) need() int64 {
	if c.Seconds > 0 && c.Seconds < int64(MinListen/time.Second) {
		return c.Seconds * 800
	}
	return MinListen.Milliseconds()
}

type pass struct {
	chapters []Chapter
	heard    map[int]int64
	ticked   []int
	since    int64
	done     bool // finished; leftover chapters still belong to the same listen
	lastKey  int
	lastEnd  int64
}

// Finishes replays one card's rows, oldest first. With a last
// saved finish, rows must start at its RowStart; the replay continues from it, so a finish
// is never counted twice and a later change to the card never rewrites an old one.
func Finishes(chapters []Chapter, last *Finish, rows []history.Entry) []Finish {
	if len(chapters) == 0 {
		return nil
	}
	p := pass{chapters: chapters, lastKey: -1}
	p.reset()
	if last != nil {
		p.resume(*last)
	}
	var found []Finish
	for _, row := range rows {
		chapter := chapterIndex(chapters, row.ChapterKey)
		if chapter < 0 || row.EndedAt <= row.StartedAt {
			continue
		}
		if last != nil && row.StartedAt <= last.RowStart {
			p.growSaved(*last, chapter, row)
			continue
		}
		if at, ok := p.hear(chapter, row); ok {
			found = append(found, Finish{CardID: row.CardID, At: at, RowStart: row.StartedAt, Chapters: int64(len(chapters)), Ticked: p.keys()})
		}
		p.lastKey, p.lastEnd = chapter, max(p.lastEnd, row.EndedAt)
	}
	return found
}

func (p *pass) reset() {
	p.heard, p.ticked, p.since, p.done = map[int]int64{}, nil, 0, false
}

func (p *pass) resume(last Finish) {
	p.done, p.lastEnd = true, last.At
	for _, key := range last.Ticked {
		if i := chapterIndex(p.chapters, key); i >= 0 {
			p.ticked = append(p.ticked, i)
			p.lastKey = i
		}
	}
}

// growSaved lets the row of the saved finish run on without counting it again.
func (p *pass) growSaved(last Finish, chapter int, row history.Entry) {
	if row.StartedAt == last.RowStart && chapter == p.lastKey {
		p.lastEnd = max(p.lastEnd, row.EndedAt)
	}
}

// hear adds one row and reports the moment it finishes the card.
func (p *pass) hear(chapter int, row history.Entry) (int64, bool) {
	length := row.EndedAt - row.StartedAt
	if p.done && p.startsAgain(chapter, row.StartedAt, length) {
		p.reset()
	}
	if !p.done && len(p.heard) > 0 && row.StartedAt-p.since > PassLength.Milliseconds() {
		p.reset()
	}
	if len(p.heard) == 0 {
		p.since = row.StartedAt
	}
	before := p.heard[chapter]
	p.heard[chapter] = before + length
	need := p.chapters[chapter].need()
	if slices.Contains(p.ticked, chapter) || before+length < need {
		return 0, false
	}
	p.ticked = append(p.ticked, chapter)
	if p.done || !p.enough() {
		return 0, false
	}
	p.done = true
	return row.StartedAt + need - before, true
}

// startsAgain tells a new listen from the rest of the finished one: a chapter already heard
// plays again. Carrying on with the same chapter in the same sitting is not again.
func (p *pass) startsAgain(chapter int, start, length int64) bool {
	carriesOn := chapter == p.lastKey && start-p.lastEnd <= history.SessionGap.Milliseconds()
	return !carriesOn && slices.Contains(p.ticked, chapter) && length >= p.chapters[chapter].need()
}

// enough is 95% of the chapters, or 95% of them without the end chapter.
func (p *pass) enough() bool {
	total, heard := len(p.chapters), len(p.ticked)
	if heard*100 >= total*95 {
		return true
	}
	if slices.Contains(p.ticked, total-1) {
		heard--
	}
	return total > 1 && heard*100 >= (total-1)*95
}

func (p *pass) keys() []string {
	keys := make([]string, 0, len(p.ticked))
	for _, i := range p.ticked {
		keys = append(keys, p.chapters[i].Key)
	}
	return keys
}

// chapterIndex finds a reported chapter key in the card's list. Players and the Library
// can pad numbers differently ("1" and "01").
func chapterIndex(chapters []Chapter, key string) int {
	if key == "" {
		return -1
	}
	if i := slices.IndexFunc(chapters, func(c Chapter) bool { return c.Key == key }); i >= 0 {
		return i
	}
	plain := strings.TrimLeft(key, "0")
	return slices.IndexFunc(chapters, func(c Chapter) bool { return c.Key != "" && strings.TrimLeft(c.Key, "0") == plain })
}

// Reached counts the chapters these rows tick, whatever the order or the time between them.
func Reached(chapters []Chapter, rows []history.Entry) int {
	heard := map[int]int64{}
	for _, row := range rows {
		if i := chapterIndex(chapters, row.ChapterKey); i >= 0 {
			heard[i] += row.EndedAt - row.StartedAt
		}
	}
	count := 0
	for i, ms := range heard {
		if ms > 0 && ms >= chapters[i].need() {
			count++
		}
	}
	return count
}
