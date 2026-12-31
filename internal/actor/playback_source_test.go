package actor

import (
	"testing"
	"time"

	"kitandbard/internal/yoto"
)

func TestPlaybackSourcePhysicalAndRemoteOverride(t *testing.T) {
	at := time.Unix(100, 0)
	s := receive(t, New(Identity{}), yoto.TopicStatus, `{"status":{"activeCard":"none","cardInserted":0,"playingStatus":0}}`, at)
	inserted := at.Add(time.Second)
	s = receive(t, s, yoto.TopicStatus, `{"status":{"activeCard":"CardA","cardInserted":1,"playingStatus":0}}`, inserted)
	playing := inserted.Add(time.Second)
	s = receive(t, s, yoto.TopicEvents, `{"cardId":"CardA","playbackStatus":"playing"}`, playing)
	first := Project(s, playing)
	if first.PlaybackSource != "physical" || first.InsertionObservedAt != inserted.UnixMilli() {
		t.Fatalf("physical evidence was lost: %#v", first)
	}
	remote := playing.Add(time.Second)
	s = receive(t, s, yoto.TopicStatus, `{"status":{"activeCard":"CardB","cardInserted":2,"playingStatus":5}}`, remote)
	if got := Project(s, remote); got.PlaybackSource != RemoteStart || got.SlotCardID != "CardA" {
		t.Fatalf("remote override replaced slot or lacked attribution: %#v", got)
	}
	s = receive(t, Disconnected(s), yoto.TopicStatus, `{"status":{"activeCard":"CardB","cardInserted":2,"playingStatus":5}}`, remote.Add(time.Second))
	if got := Project(s, remote.Add(time.Second)); got.PlaybackSource != "remote_unknown" {
		t.Fatalf("reconnect inferred an app: %#v", got)
	}
}

func TestPlaybackSourceMatchesSplitRemotePlayOnce(t *testing.T) {
	at := time.Unix(100, 0)
	s := receive(t, New(Identity{}), yoto.TopicEvents, `{"cardId":"CardB","playbackStatus":"stopped"}`, at)
	s.playCandidate = playCandidate{send: PlaySend{ID: "send", CardID: "CardA"}, start: at.Add(time.Second), chapter: "1", track: "1"}
	playing := at.Add(2 * time.Second)
	s = receive(t, s, yoto.TopicEvents, `{"cardId":"CardA","playbackStatus":"playing"}`, playing)
	s = receive(t, s, yoto.TopicStatus, `{"status":{"activeCard":"CardA","cardInserted":2,"playingStatus":5}}`, playing.Add(time.Second))
	s = receive(t, s, yoto.TopicEvents, `{"cardId":"CardA","chapterKey":"1","trackKey":"1","playbackStatus":"playing"}`, playing.Add(2*time.Second))
	if got := Project(s, playing.Add(2*time.Second)); got.PlaybackSource != "kit_and_bard" || got.PlaySendID != "send" || !s.playCandidate.start.IsZero() {
		t.Fatalf("split reports did not confirm the local play: %#v", got)
	}
	s.playCandidate = playCandidate{send: PlaySend{ID: "repeat", CardID: "CardA"}, start: playing.Add(3 * time.Second)}
	s = receive(t, s, yoto.TopicEvents, `{"cardId":"CardA","chapterKey":"1","trackKey":"1","playbackStatus":"playing"}`, playing.Add(4*time.Second))
	if got := Project(s, playing.Add(4*time.Second)); got.PlaySendID != "send" {
		t.Fatalf("a duplicate report confirmed a different send: %#v", got)
	}
}
