package routinerun

import (
	"context"
	"time"

	"kitandbard/internal/yoto"
)

// streamCheckTimeout bounds one routine stream check; the check itself stops at 10 s.
const streamCheckTimeout = 15 * time.Second

// StreamCheck is the routine stream check. Check reports whether a card's stream
// track answered (server check, cached and shared); Down tells the household.
type StreamCheck struct {
	Check func(ctx context.Context, card, chapter, track string) (up bool, err error)
	Down  func(routine, card string)
}

// preflight checks the stream the routine just started. It runs after the play command was
// handed over, so a slow or failed check never delays or blocks playback: a server
// check does not prove the player's own path, and the player's playback stays the final
// word.
func (r *Runner) preflight(ctx context.Context, routine, card, chapter, track string) {
	check := r.opts.Streams
	if check == nil || check.Check == nil || check.Down == nil {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, streamCheckTimeout)
	defer cancel()
	detail, err := r.opts.Library.Detail(ctx, card)
	if err != nil {
		return
	}
	chapter, track, ok := streamTrack(detail, chapter, track)
	if !ok {
		return
	}
	up, err := check.Check(ctx, card, chapter, track)
	if err != nil || up || ctx.Err() != nil {
		return
	}
	r.opts.Logger.WarnContext(ctx, "a routine's stream did not answer the server check")
	check.Down(routine, detail.Card.Title)
}

// streamTrack is the track a start plays first: the named track, else the named chapter's
// first track, else the card's first track. False unless that track is a stream.
func streamTrack(detail yoto.CardDetail, chapterKey, trackKey string) (string, string, bool) {
	for _, chapter := range detail.Chapters {
		if len(chapter.Tracks) == 0 || (chapterKey != "" && chapter.Key != chapterKey) {
			continue
		}
		for _, track := range chapter.Tracks {
			if trackKey == "" || track.Key == trackKey {
				return chapter.Key, track.Key, track.Type == "stream"
			}
		}
		return "", "", false
	}
	return "", "", false
}
