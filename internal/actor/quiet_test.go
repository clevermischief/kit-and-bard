package actor

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"
	"time"

	"kitandbard/internal/yoto"
)

type sentNames struct{ names []string }

func (c *sentNames) Send(_ context.Context, command yoto.Command) error {
	c.names = append(c.names, command.Name)
	return nil
}

func (*sentNames) Close() {}

// A play that turns unknown is checked at once, at most every checkEvery.
func TestAPlayTurningUnknownIsCheckedAtOnce(t *testing.T) {
	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, nil))
	at := time.Unix(1800000000, 0)
	s := receive(t, New(Identity{Name: "Big", Model: "v3"}), yoto.TopicEvents, resumeStreamEvent, at)
	q := quietWatch{logger: logger}
	conn := &sentNames{}
	check := func(now time.Time) {
		t.Helper()
		if err := q.check(context.Background(), conn, s, Project(s, now), now); err != nil {
			t.Fatal(err)
		}
	}
	check(at.Add(time.Second))
	if len(conn.names) != 0 {
		t.Fatal("a playing player was asked", conn.names)
	}
	check(at.Add(FreshFor)) // lapsed
	if len(conn.names) != 2 || !strings.Contains(logs.String(), "cause=lapsed") {
		t.Fatal("a lapsed play was not checked", conn.names, logs.String())
	}
	s = receive(t, s, yoto.TopicEvents, resumeStreamEvent, at.Add(FreshFor+time.Second))
	check(at.Add(FreshFor + time.Second))
	s = receive(t, s, yoto.TopicStatus, `{"status":{"playingStatus":0}}`, at.Add(FreshFor+20*time.Second))
	check(at.Add(FreshFor + 20*time.Second))
	if len(conn.names) != 4 || !strings.Contains(logs.String(), "cause=reported") {
		t.Fatal("a reported unknown was not checked", conn.names, logs.String())
	}
	s = receive(t, s, yoto.TopicEvents, resumeStreamEvent, at.Add(FreshFor+21*time.Second))
	check(at.Add(FreshFor + 21*time.Second))
	s = receive(t, s, yoto.TopicStatus, `{"status":{"playingStatus":0}}`, at.Add(FreshFor+40*time.Second))
	check(at.Add(FreshFor + 22*time.Second))
	if len(conn.names) != 4 {
		t.Fatal("checks were not spaced", conn.names)
	}
}

// A quiet spell while playing is logged once when it passes QuietAfter, and again with its
// length when the player is heard.
func TestAQuietSpellIsLoggedOnceWithItsLength(t *testing.T) {
	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, nil))
	at := time.Unix(1800000000, 0)
	q := quietWatch{logger: logger}
	first := packet(t, yoto.TopicEvents, resumeStreamEvent)
	s := New(Identity{Name: "Big", Model: "v3"})
	q.heard(s, receipt{first, at})
	s = Apply(s, first, at)
	q.tick(s, at.Add(QuietAfter-time.Second))
	if logs.Len() != 0 {
		t.Fatal("logged too soon", logs.String())
	}
	q.tick(s, at.Add(QuietAfter))
	q.tick(s, at.Add(QuietAfter+time.Second))
	if strings.Count(logs.String(), "went quiet") != 1 || !strings.Contains(logs.String(), "last_topic=data/events") {
		t.Fatal(logs.String())
	}
	again := packet(t, yoto.TopicStatus, `{"status":{"playingStatus":2}}`)
	q.heard(s, receipt{again, at.Add(186 * time.Second)})
	if !strings.Contains(logs.String(), "quiet_seconds=186") || !strings.Contains(logs.String(), "topic=data/status") {
		t.Fatal(logs.String())
	}
}

func packet(t *testing.T, topic yoto.Topic, payload string) Packet {
	t.Helper()
	p, err := Decode(topic, []byte(payload))
	if err != nil {
		t.Fatal(err)
	}
	return p
}
