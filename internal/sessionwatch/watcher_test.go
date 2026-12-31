package sessionwatch

import (
	"context"
	"fmt"
	"log/slog"
	"testing"
	"time"

	"kitandbard/internal/actor"
	"kitandbard/internal/services"
	"kitandbard/internal/streamwatch"
	"kitandbard/internal/yoto"
)

// A book on one card, a stream track for each of its three parts, as a connected service
// gives them for one listener. Every value is invented.
const (
	card   = "card1"
	player = "player1"
	shelf  = int64(4)
)

func partURL(part string) string { return "http://10.0.0.5/s/abc/chapter-" + part + ".mp3" }

type fakeServices struct {
	addresses    []services.Address
	sessions     []services.Session
	sessionErr   error
	lists, reads int
	commands     []string // each command sent: connection, session, name
	speeds       services.Speeds
	commandErr   error
}

func (f *fakeServices) Connections(context.Context) ([]services.Connection, error) {
	return []services.Connection{{ID: shelf, HasKey: true}}, nil
}

func (f *fakeServices) Addresses(context.Context, int64) ([]services.Address, error) {
	f.lists++
	return f.addresses, nil
}

func (f *fakeServices) Sessions(context.Context, int64) ([]services.Session, error) {
	f.reads++
	return f.sessions, f.sessionErr
}

func (f *fakeServices) Command(_ context.Context, connection int64, session string, in services.Command) (services.Speeds, error) {
	f.commands = append(f.commands, fmt.Sprint(connection, " ", session, " ", in.Name))
	return f.speeds, f.commandErr
}

type fakeLibrary struct {
	sources yoto.CardSources
}

func (f fakeLibrary) Sources(context.Context, string) (yoto.CardSources, error) {
	return f.sources, nil
}
func (f fakeLibrary) Detail(context.Context, string) (yoto.CardDetail, error) {
	return yoto.CardDetail{Revision: "detail-7"}, nil
}
func (f fakeLibrary) ValidateSelection(context.Context, yoto.CardSelection) error { return nil }

type sent struct {
	player  string
	request actor.ControlRequest
}

type fixture struct {
	*Watcher
	services *fakeServices
	library  *fakeLibrary
	now      time.Time
	sent     []sent
	redraws  int
	answer   error // what a command comes to
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{now: time.UnixMilli(1800000000000), services: &fakeServices{}, library: &fakeLibrary{sources: yoto.CardSources{}}}
	for _, part := range []string{"1", "2", "3"} {
		f.library.sources[[2]string{"ch" + part, "t" + part}] = yoto.TrackSource{Stream: true, URL: partURL(part)}
		f.services.addresses = append(f.services.addresses,
			services.Address{ID: "book.sam.part-" + part, Item: "book", URL: partURL(part), Listener: "sam", Part: int(part[0] - '0')})
	}
	f.services.addresses = append(f.services.addresses, services.Address{ID: "book.sam", Item: "book", URL: "http://10.0.0.5/s/abc", Listener: "sam"},
		services.Address{ID: "book.alex.part-2", Item: "book", URL: "http://10.0.0.5/s/xyz/chapter-2.mp3", Listener: "alex", Part: 2})
	var err error
	f.Watcher, err = New(Options{Services: f.services, Library: f.library, Now: func() time.Time { return f.now }, Changed: func() { f.redraws++ },
		Logger: slog.New(slog.DiscardHandler),
		Commands: func(_ context.Context, id string, request actor.ControlRequest) error {
			f.sent = append(f.sent, sent{id, request})
			return f.answer
		}})
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// on reports the player playing one part's track, with a revision.
func (f *fixture) on(part, revision string) {
	f.Observe(context.Background(), []streamwatch.Observation{{PlayerID: player, CardID: card, ChapterKey: "ch" + part, TrackKey: "t" + part,
		Revision: revision, Online: true, Stream: true, Playing: true}})
}

// hears sets the one session: the sound is in a part, heard on a part's address.
func (f *fixture) hears(part int, onPart string, position time.Duration) {
	f.services.sessions = []services.Session{{ID: "s1", Item: "book", Listener: services.Listener{ID: "sam", Label: "Sam"}, HeardOn: []string{"book.sam.part-" + onPart},
		Part: part, PartTitle: "Part", PartClock: &services.Clock{Position: position, Length: 10 * time.Minute},
		ItemClock: &services.Clock{Position: position + time.Hour, Length: 5 * time.Hour}, Rate: 1, Read: f.now}}
}

func (f *fixture) actions() []string {
	out := []string{}
	for _, command := range f.sent {
		out = append(out, command.request.Action)
	}
	return out
}

func same(t *testing.T, what string, got, want []string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s: got %v, want %v", what, got, want)
	}
	for i := range got {
		if got[i] != want[i] {
			t.Fatalf("%s: got %v, want %v", what, got, want)
		}
	}
}

func TestNothingIsAskedWhileNoPlayerPlaysAStream(t *testing.T) {
	f := newFixture(t)
	f.Observe(t.Context(), []streamwatch.Observation{{PlayerID: player, CardID: card, ChapterKey: "ch1", TrackKey: "t1", Online: true, Stream: true}}) // paused
	if wait := f.round(t.Context()); wait != idle || f.services.lists+f.services.reads != 0 || f.redraws != 0 {
		t.Fatal(wait, f.services.lists, f.services.reads, f.redraws)
	}
}

func TestAPlayerOnAServicesAddressShowsItsSession(t *testing.T) {
	f := newFixture(t)
	f.on("2", "r1")
	f.hears(2, "2", 30*time.Second)
	f.round(t.Context())
	got := f.Get(player, card, "ch2", "t2")
	if got == nil || got.Listener != "Sam" || got.Part != 2 || got.PartClock.Position != 30*time.Second || got.ItemClock.Length != 5*time.Hour || f.redraws != 1 {
		t.Fatalf("%+v, %d redraws", got, f.redraws)
	}
	// The match is for that track alone: another track, card or player shows nothing.
	if f.Get(player, card, "ch3", "t3") != nil || f.Get(player, "card2", "ch2", "t2") != nil || f.Get("player2", card, "ch2", "t2") != nil {
		t.Fatal("a session was shown on a track it was not matched on")
	}
	same(t, "commands", f.actions(), []string{})
}

func TestTheTileIsRedrawnOnlyForNews(t *testing.T) {
	f := newFixture(t)
	f.on("2", "r1")
	f.hears(2, "2", 30*time.Second)
	f.round(t.Context())
	// Five seconds on, the service says what the shown clock has counted on to: no redraw.
	f.now = f.now.Add(5 * time.Second)
	f.hears(2, "2", 35*time.Second)
	f.round(t.Context())
	if f.redraws != 1 || f.Get(player, card, "ch2", "t2").PartClock.Position != 30*time.Second {
		t.Fatalf("an agreeing reading redrew the tile (%d)", f.redraws)
	}
	// A jump is news, and so is a pause.
	f.now = f.now.Add(5 * time.Second)
	f.hears(2, "2", 4*time.Minute)
	f.round(t.Context())
	f.services.sessions[0].Paused = true
	f.round(t.Context())
	if f.redraws != 3 || !f.Get(player, card, "ch2", "t2").Paused {
		t.Fatalf("%d redraws", f.redraws)
	}
	// The service stops listing the address: the tile goes back to the card's own words.
	f.services.sessions = nil
	f.round(t.Context())
	if f.Get(player, card, "ch2", "t2") != nil || f.redraws != 4 {
		t.Fatal("a session that ended stayed on the tile")
	}
	same(t, "commands", f.actions(), []string{})
}

func TestAPlayerBehindTheSoundIsAskedWhereItIsAndThenMoved(t *testing.T) {
	f := newFixture(t)
	f.on("1", "r1")
	f.hears(2, "1", 3*time.Second) // the sound is in part 2, heard on part 1's address
	if wait := f.round(t.Context()); wait != settle {
		t.Fatal(wait)
	}
	same(t, "the ask", f.actions(), []string{"refresh"})
	// No answer yet: nothing is sent on what the player said before.
	f.now = f.now.Add(2 * time.Second)
	f.round(t.Context())
	same(t, "before the answer", f.actions(), []string{"refresh"})
	// The answer: still this card's part 1, playing.
	f.on("1", "r2")
	f.round(t.Context())
	same(t, "the move", f.actions(), []string{"refresh", "card_navigate"})
	move := f.sent[1]
	want := yoto.CardSelection{CardID: card, ChapterKey: "ch2", TrackKey: "t2", Revision: "detail-7"}
	if move.player != player || move.request.Revision != "r2" || *move.request.Start != want {
		t.Fatalf("%+v %+v", move.request, *move.request.Start)
	}
	// One attempt for a change of part, however long the player takes to follow.
	f.now = f.now.Add(10 * time.Second)
	f.on("1", "r3")
	f.round(t.Context())
	same(t, "once", f.actions(), []string{"refresh", "card_navigate"})
	// The player followed: the report agrees with it and nothing more is sent.
	f.on("2", "r4")
	f.hears(2, "2", 20*time.Second)
	f.round(t.Context())
	same(t, "after", f.actions(), []string{"refresh", "card_navigate"})
	// The next change of part is followed in its turn.
	f.hears(3, "2", time.Second)
	f.round(t.Context())
	same(t, "the next change", f.actions(), []string{"refresh", "card_navigate", "refresh"})
}

func TestTheChildsChoiceWins(t *testing.T) {
	for name, after := range map[string]func(*fixture){
		"paused on the player":  func(f *fixture) { f.Observe(context.Background(), nil) },
		"moved to another part": func(f *fixture) { f.on("3", "r2"); f.hears(3, "3", 0) },
		"no answer":             func(f *fixture) {},
	} {
		f := newFixture(t)
		f.on("1", "r1")
		f.hears(2, "1", 3*time.Second)
		f.round(t.Context())
		after(f)
		for range 6 {
			f.now = f.now.Add(5 * time.Second)
			f.round(t.Context())
		}
		same(t, name, f.actions(), []string{"refresh"})
		// A player that answers after the move was given up is still left alone.
		if name == "no answer" {
			f.on("1", "r9")
			f.round(t.Context())
			same(t, name+", late", f.actions(), []string{"refresh"})
		}
	}
}

func TestAPlayerThatReportedAgainIsTriedOnceMoreOnThatReport(t *testing.T) {
	f := newFixture(t)
	f.on("1", "r1")
	f.hears(2, "1", 3*time.Second)
	f.round(t.Context())
	f.now = f.now.Add(2 * time.Second)
	f.on("1", "r2")
	f.answer = actor.ErrControlChanged
	f.round(t.Context())
	f.on("1", "r3")
	f.answer = nil
	f.round(t.Context())
	same(t, "commands", f.actions(), []string{"refresh", "card_navigate", "card_navigate"})
	if f.sent[2].request.Revision != "r3" {
		t.Fatal(f.sent[2].request.Revision)
	}
}

func TestNothingMovesWithoutOneTrackForThePartOrBackwards(t *testing.T) {
	for name, arrange := range map[string]func(*fixture){
		"the sound is in an earlier part": func(f *fixture) { f.on("2", "r1"); f.hears(1, "2", 0) },
		"the card has no track for the part": func(f *fixture) {
			delete(f.library.sources, [2]string{"ch2", "t2"})
			f.on("1", "r1")
			f.hears(2, "1", 0)
		},
		"the card has two tracks for the part": func(f *fixture) {
			f.library.sources[[2]string{"ch9", "t9"}] = yoto.TrackSource{Stream: true, URL: partURL("2")}
			f.on("1", "r1")
			f.hears(2, "1", 0)
		},
		"the address is for the whole title": func(f *fixture) {
			f.library.sources[[2]string{"ch1", "t1"}] = yoto.TrackSource{Stream: true, URL: "http://10.0.0.5/s/abc"}
			f.on("1", "r1")
			f.services.sessions = []services.Session{{ID: "s1", Item: "book", HeardOn: []string{"book.sam"}, Part: 2, Rate: 1, Read: f.now}}
		},
	} {
		f := newFixture(t)
		arrange(f)
		for range 3 {
			f.round(t.Context())
			f.now = f.now.Add(2 * time.Second)
		}
		same(t, name, f.actions(), []string{})
		if name != "the card has no track for the part" && f.redraws == 0 {
			t.Fatalf("%s: the session was not shown", name)
		}
	}
}

func TestAServiceThatRefusesIsLeftAloneForAWhile(t *testing.T) {
	f := newFixture(t)
	f.on("1", "r1")
	f.services.sessionErr = services.Failure{Code: services.FailGrant}
	for range 10 { // fifty seconds: longer than a service that merely failed is left alone
		f.round(t.Context())
		f.now = f.now.Add(every)
	}
	if f.services.reads != 1 || f.Get(player, card, "ch1", "t1") != nil {
		t.Fatalf("asked %d times", f.services.reads)
	}
	// A parent has let this key see sessions: it is noticed within two minutes.
	f.services.sessionErr = nil
	f.hears(1, "1", time.Minute)
	f.now = f.now.Add(refusedFor)
	f.round(t.Context())
	if f.services.reads != 2 || f.Get(player, card, "ch1", "t1") == nil {
		t.Fatalf("asked %d times", f.services.reads)
	}
}

func TestTheAddressListIsReadAgainForAnAddressItDoesNotHold(t *testing.T) {
	f := newFixture(t)
	all := f.services.addresses
	f.services.addresses = nil // the card was made after the list was last read
	f.on("1", "r1")
	f.hears(1, "1", time.Minute)
	f.round(t.Context())
	f.services.addresses = all
	f.now = f.now.Add(every)
	f.round(t.Context())
	if f.services.lists != 1 || f.services.reads != 0 {
		t.Fatalf("lists %d, reads %d", f.services.lists, f.services.reads)
	}
	f.now = f.now.Add(relist)
	f.round(t.Context())
	if f.services.lists != 2 || f.Get(player, card, "ch1", "t1") == nil {
		t.Fatalf("lists %d", f.services.lists)
	}
	// A known address needs no new list until the list is old.
	f.now = f.now.Add(time.Minute)
	f.round(t.Context())
	if f.services.lists != 2 {
		t.Fatalf("lists %d", f.services.lists)
	}
}

func TestTheServiceIsReadAgainJustAfterAPartIsDueToEnd(t *testing.T) {
	now := time.UnixMilli(1800000000000)
	session := services.Session{PartClock: &services.Clock{Position: 8 * time.Second, Length: 10 * time.Second}, Rate: 1, Read: now}
	if got := untilPartEnds(session, now); got != 2*time.Second+afterPart {
		t.Fatal(got)
	}
	session.Rate = 2
	if got := untilPartEnds(session, now.Add(500*time.Millisecond)); got != 500*time.Millisecond+afterPart {
		t.Fatal(got)
	}
	session.Paused = true
	if got := untilPartEnds(session, now); got != every {
		t.Fatal(got)
	}
	if got := untilPartEnds(services.Session{Rate: 1, Read: now}, now); got != every {
		t.Fatal(got)
	}
}

func TestEveryReadingMatchedToAPlayerIsHandedOnForActivity(t *testing.T) {
	f := newFixture(t)
	var heard []string
	f.opts.Heard = func(id, onCard, chapter, track string, playing Playing) {
		heard = append(heard, fmt.Sprintf("%s %s %s %s part %d at %s", id, onCard, chapter, track, playing.Part, playing.ItemClock.Position))
	}
	f.on("2", "r1")
	f.hears(2, "2", 30*time.Second)
	f.round(t.Context())
	f.round(t.Context()) // the same reading again is still a reading
	f.hears(2, "3", 40*time.Second)
	f.round(t.Context()) // heard on an address no player is on
	want := fmt.Sprintf("%s %s ch2 t2 part 2 at 1h0m30s", player, card)
	same(t, "readings", heard, []string{want, want})
}
