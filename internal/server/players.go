package server

import (
	"net/http"

	"kitandbard/internal/daynight"
)

// PlayerView is a read-only projection, not a raw platform payload. Nullable
// telemetry preserves unknown values; zero battery/volume are valid readings.
type PlayerView struct {
	LastMessageAt      int64  `json:"last_message_at,omitempty"`
	LastUpdateAt       int64  `json:"last_update_at,omitempty"`
	MQTTSession        string `json:"mqtt_session,omitempty"`
	PositionObservedAt int64  `json:"position_observed_at,omitempty"`
	ActiveCardID       string `json:"active_card_id"`
	// DisplayCardID identifies reported playback even between slot status replies.
	DisplayCardID         string `json:"display_card_id,omitempty"`
	LastCardID            string `json:"last_card_id,omitempty"`
	LastCoverURL          string `json:"last_cover_url,omitempty"`
	ActiveChapterKey      string `json:"active_chapter_key"`
	ActiveTrackKey        string `json:"active_track_key"`
	CardStartControllable bool   `json:"can_start_card"`
	ShellColour           string `json:"shell_colour"`
	ID                    string `json:"id"`
	Name                  string `json:"name"`
	Model                 string `json:"model"`
	Firmware              string `json:"firmware,omitempty"`
	Connection            string `json:"connection"`
	Playback              string `json:"playback"`
	CardPresence          string `json:"card_presence"`
	CardTitle             string `json:"card_title"`
	LastCard              string `json:"last_card"`
	TrackTitle            string `json:"track_title"`
	ChapterTitle          string `json:"chapter_title"`
	ChapterNumber         int64  `json:"chapter_number"`
	// ChapterLabel is the overlayLabel the player draws for the playing item; "" for none.
	ChapterLabel string `json:"chapter_label"`
	CoverURL     string `json:"cover_url"`
	// Stream is true while the playing track is a card stream track.
	Stream                 bool   `json:"stream"`
	IconURL                string `json:"icon_url"`
	SlotCardTitle          string `json:"slot_card_title"`
	SlotCoverURL           string `json:"slot_cover_url"`
	CardInserted           bool   `json:"card_inserted"`
	Position               *int64 `json:"position"`
	Duration               *int64 `json:"duration"`
	Battery                *int64 `json:"battery"`
	Charging               *bool  `json:"charging"`
	HeadphoneConnection    string `json:"headphone_connection,omitempty"`
	HeadphoneVolumeLimited *bool  `json:"headphone_volume_limited,omitempty"`
	Volume                 *int64 `json:"volume"`
	ObservedAt             int64  `json:"observed_at"`
	ControlRevision        string `json:"control_revision"`
	PlaybackControllable   bool   `json:"can_control_playback"`
	CanRefresh             bool   `json:"can_refresh"`
	VolumeStep             *int64 `json:"volume_step"`
	// VolumeMax is the limit the player reports in force now, in steps (events).
	VolumeMax *int64 `json:"volume_max"`
	// DayMode is true in day mode, false in night mode, null when not reported lately.
	DayMode *bool `json:"day_mode"`
	// DayNight is the player's day and night limits and start times, null before the first read.
	DayNight             *daynight.Schedule `json:"day_night"`
	LightControllable    bool               `json:"can_control_light"`
	SleepTimerActive     *bool              `json:"sleep_timer_active"`
	SleepTimerSeconds    *int64             `json:"sleep_timer_seconds"`
	SleepTimerObservedAt int64              `json:"sleep_timer_observed_at"`
	// StreamingSince is when the player began streaming this track (0 if not).
	StreamingSince int64 `json:"streaming_since"`
	// Session is what a connected service is really playing on this stream track; null
	// when the track is not one of its addresses, or the service says nothing of it.
	Session *PlayerSession `json:"session"`
}

// PlayerSession is a connected service's listening session as a player's tile shows it.
// Each clock is a baseline in milliseconds, read at ObservedAt by this server's
// clock: the page counts on from there at Rate while Paused is false. A position is null
// when the service gave no such clock, and a length of 0 is unknown. Nothing here is stored.
type PlayerSession struct {
	Listener     string  `json:"listener"`
	Part         int64   `json:"part"`
	PartTitle    string  `json:"part_title"`
	Paused       bool    `json:"paused"`
	Rate         float64 `json:"rate"`
	ObservedAt   int64   `json:"observed_at"`
	PartPosition *int64  `json:"part_position"`
	PartLength   int64   `json:"part_length"`
	ItemPosition *int64  `json:"item_position"`
	ItemLength   int64   `json:"item_length"`
	// Controls are the commands the session takes now: empty when the service does
	// not let Kit & Bard send any. Rates are the speeds to offer while it lists rate.
	Controls []string  `json:"controls"`
	Rates    []float64 `json:"rates"`
}

// PlayerList distinguishes unavailable discovery from an actually empty fleet.
type PlayerList struct {
	Status  string       `json:"status"`
	Players []PlayerView `json:"players"`
}

func (a *accountHandlers) listPlayers(w http.ResponseWriter, r *http.Request) {
	status, err := a.opts.Vault.Inspect(r.Context())
	if err != nil {
		apiError(w, http.StatusServiceUnavailable, "players_unavailable")
		return
	}
	if status != "not_linked" && status != "needs_sign_in" {
		if a.opts.Players != nil {
			replyJSON(w, http.StatusOK, a.opts.Players.Current())
			return
		}
		// An isolated server may omit the source. Never imply a linked household
		// has no players or silently substitute demo data for private live state.
		status = "unavailable"
	}
	replyJSON(w, http.StatusOK, PlayerList{Status: status, Players: []PlayerView{}})
}
