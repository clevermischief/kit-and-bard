package server

import (
	"context"
	"errors"
	"net/http"
	"time"

	"kitandbard/internal/battery"
	"kitandbard/internal/history"
)

// forecastDays of a player's log teach its model and give its track record.
const forecastDays = 14

// batteryForecast is the battery ahead for one player: to full while charging, to empty while
// playing, with the replayed track record. It reads only this instance's own log and History.
func (a *accountHandlers) batteryForecast(w http.ResponseWriter, r *http.Request) {
	if a.opts.Battery == nil || a.opts.HistorySettings == nil {
		apiError(w, 503, "battery_unavailable")
		return
	}
	id := r.PathValue("id")
	if id == "" || len(id) > 128 {
		apiError(w, 400, "invalid_battery_filter")
		return
	}
	now := a.opts.Now()
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	samples, err := a.forecastSamples(ctx, id, now)
	if err != nil {
		apiError(w, 503, "battery_unavailable")
		return
	}
	replyJSON(w, 200, battery.Look(battery.Situation{Samples: samples, Plays: a.forecastPlays(ctx, id, now),
		Playing: a.playingNow(id), Now: now.UnixMilli()}))
}

// forecastSamples reads the last forecastDays of the log, or the last three when that is too
// many readings for one report.
func (a *accountHandlers) forecastSamples(ctx context.Context, id string, now time.Time) ([]battery.BatterySample, error) {
	historyDays := a.opts.HistorySettings.Retention().Days
	var err error
	for _, days := range []int{forecastDays, 3} {
		f := battery.Filter{PlayerID: id, Now: now.UnixMilli(), From: now.AddDate(0, 0, -days).UnixMilli(), To: now.UnixMilli() + 1,
			HistoryCutoff: now.AddDate(0, 0, -historyDays).UnixMilli()}
		var report battery.BatteryReport
		report, err = a.opts.Battery.BatteryReport(ctx, f)
		if err == nil {
			return report.Samples, nil
		}
		if !errors.Is(err, battery.ErrTooLarge) {
			return nil, err
		}
	}
	return nil, err
}

// forecastPlays are History's plays on this player; none when History is unavailable, and the
// model then counts every awake minute as idle.
func (a *accountHandlers) forecastPlays(ctx context.Context, id string, now time.Time) []battery.Listening {
	source, ok := a.opts.History.(HistoryReportSource)
	if !ok {
		return nil
	}
	entries, err := source.HistoryReport(ctx, history.Filter{From: now.AddDate(0, 0, -forecastDays).UnixMilli(), To: now.UnixMilli() + 1, Player: id})
	if err != nil {
		return nil
	}
	plays := make([]battery.Listening, 0, len(entries))
	for _, e := range entries {
		if e.EndedAt > e.StartedAt {
			plays = append(plays, battery.Listening{Start: e.StartedAt, End: e.EndedAt})
		}
	}
	return plays
}

func (a *accountHandlers) playingNow(id string) bool {
	if a.opts.Players == nil {
		return false
	}
	for _, p := range a.opts.Players.Current().Players {
		if p.ID == id {
			return p.Playback == "playing"
		}
	}
	return false
}
