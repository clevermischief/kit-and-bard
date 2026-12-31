package routinerun

import (
	"context"
	"errors"
	"strconv"

	"kitandbard/internal/actor"
	"kitandbard/internal/commandlog"
	"kitandbard/internal/library"
	"kitandbard/internal/routines"
	"kitandbard/internal/yoto"
)

// dispatch sends one command in a tracked goroutine; the loop gets the result back.
// The core keeps one command in flight per run.
func (r *Runner) dispatch(ctx context.Context, record routines.Record, command routines.Command) {
	r.work.Add(1)
	go func() {
		defer r.work.Done()
		source := commandlog.CommandSource{Kind: commandlog.KindRoutine, ID: record.Run.RoutineID, Name: record.Run.Name, Via: "routine"}
		res := r.send(commandlog.WithSource(ctx, source), record.Run.PlayerID, command)
		select {
		case r.results <- result{runID: record.ID, result: res}:
		case <-ctx.Done():
			return
		}
		if command.Action == "card_start" && res.Outcome == routines.ResultSent {
			r.preflight(ctx, record.Run.Name, command.CardID, res.ChapterKey, res.TrackKey)
		}
	}()
}

func (r *Runner) send(ctx context.Context, player string, command routines.Command) routines.Result {
	ctx, cancel := context.WithTimeout(ctx, commandTimeout)
	defer cancel()
	request, res, err := r.request(ctx, player, command)
	if err != nil || res.Outcome == routines.ResultFinished {
		if err != nil {
			res.Outcome = outcome(err)
		}
		return res
	}
	res.Outcome = outcome(r.opts.Commands(ctx, player, request))
	return res
}

// outcome maps a send error to what the core does next. A broker handoff is "sent"; an
// unknown handoff is never replayed.
func outcome(err error) routines.Outcome {
	switch {
	case err == nil:
		return routines.ResultSent
	case errors.Is(err, actor.ErrControlUncertain):
		return routines.ResultUncertain
	case errors.Is(err, actor.ErrControlInvalid), errors.Is(err, library.ErrCardMissing):
		return routines.ResultFailed
	default: // busy, changed, unavailable or a passing error: try again
		return routines.ResultRetry
	}
}

// request builds the guarded request. The revision is read last, after any card detail
// fetch, so it is the player's current one.
func (r *Runner) request(ctx context.Context, player string, command routines.Command) (actor.ControlRequest, routines.Result, error) {
	request := actor.ControlRequest{Action: command.Action}
	var res routines.Result
	switch command.Action {
	case "volume_set":
		level := int64(command.Level)
		request.Action, request.Level = actor.ActionVolumeSet, &level
	case "night_light":
		color, ok := lightColor(command.Colour)
		if !ok {
			return request, res, actor.ErrControlInvalid
		}
		request.Color = &color
	case "sleep_timer":
		seconds := int64(command.Seconds)
		request.Seconds = &seconds
	case "card_start":
		selection, start, err := r.selection(ctx, player, command)
		if err != nil || start.Outcome == routines.ResultFinished {
			return request, start, err
		}
		request.Start, res = &selection, start
	}
	request.Revision = r.revision(player)
	return request, res, nil
}

func (r *Runner) selection(ctx context.Context, player string, command routines.Command) (yoto.CardSelection, routines.Result, error) {
	detail, err := r.opts.Library.Detail(ctx, command.CardID)
	if err != nil {
		return yoto.CardSelection{}, routines.Result{}, err
	}
	selection := yoto.CardSelection{CardID: command.CardID, ChapterKey: command.ChapterKey, TrackKey: command.TrackKey, Revision: detail.Revision}
	if command.NextChapter {
		last, err := r.opts.Store.LastRoutineChapter(ctx, player, command.CardID)
		if err != nil {
			return yoto.CardSelection{}, routines.Result{}, err
		}
		chapter, track, ok := nextChapter(detail, last)
		if !ok {
			return selection, routines.Result{Outcome: routines.ResultFinished}, nil
		}
		selection.ChapterKey, selection.TrackKey = chapter, track
	}
	if command.FromStart && seekable(detail, selection.ChapterKey, selection.TrackKey) {
		zero := 0
		selection.SecondsIn = &zero
	}
	return selection, routines.Result{ChapterKey: selection.ChapterKey, TrackKey: selection.TrackKey}, nil
}

// nextChapter is the chapter after last in the card's order, or the first one when
// last is unknown. False after the last chapter: the card is finished.
func nextChapter(detail yoto.CardDetail, last string) (string, string, bool) {
	playable := make([]yoto.CardChapter, 0, len(detail.Chapters))
	for _, chapter := range detail.Chapters {
		if chapter.Key != "" && len(chapter.Tracks) > 0 && chapter.Tracks[0].Key != "" {
			playable = append(playable, chapter)
		}
	}
	next := 0
	for i, chapter := range playable {
		if chapter.Key == last {
			next = i + 1
		}
	}
	if next >= len(playable) {
		return "", "", false
	}
	return playable[next].Key, playable[next].Tracks[0].Key, true
}

// seekable reports whether the track takes a start position: not a stream, and of known
// length. Without one, starting the track by its keys begins it anyway.
func seekable(detail yoto.CardDetail, chapterKey, trackKey string) bool {
	for _, chapter := range detail.Chapters {
		for _, track := range chapter.Tracks {
			if chapter.Key == chapterKey && track.Key == trackKey {
				return track.Type != "stream" && track.Duration != nil && *track.Duration > 0
			}
		}
	}
	return false
}

func lightColor(colour string) (actor.LightColor, bool) {
	if len(colour) != 7 || colour[0] != '#' {
		return actor.LightColor{}, false
	}
	value, err := strconv.ParseUint(colour[1:], 16, 32)
	if err != nil {
		return actor.LightColor{}, false
	}
	return actor.LightColor{Red: int64(value >> 16 & 0xff), Green: int64(value >> 8 & 0xff), Blue: int64(value & 0xff)}, true
}

func (r *Runner) revision(player string) string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.latest[player].ControlRevision
}

// player converts the latest published view to what the core reads.
func (r *Runner) player(id string) routines.Player {
	r.mu.Lock()
	s, ok := r.latest[id]
	r.mu.Unlock()
	if !ok {
		return routines.Player{}
	}
	p := routines.Player{Online: s.Connection == "online", Model: s.Player.Model, CardID: s.CardID, ChapterKey: s.ChapterKey, TrackKey: s.TrackKey,
		Presence: s.CardPresence, Playback: s.Playback, VolumeStep: steps(s.VolumeStep), VolumeMax: steps(s.VolumeMax),
		Position: s.Position, Duration: s.Duration}
	if r.opts.Stream != nil {
		p.Stream, p.Part = r.opts.Stream(id, s.CardID, s.ChapterKey, s.TrackKey)
	}
	if s.PositionObservedAt > 0 {
		p.PositionAt = timeMilli(s.PositionObservedAt)
	}
	if s.SleepTimerActive != nil && *s.SleepTimerActive {
		p.SleepActive = true
		if s.SleepTimerSeconds != nil {
			p.SleepSeconds = *s.SleepTimerSeconds
		}
	}
	return p
}

func steps(v *int64) *int {
	if v == nil {
		return nil
	}
	n := int(*v)
	return &n
}
