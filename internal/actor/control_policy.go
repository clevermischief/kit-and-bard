package actor

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"time"

	"kitandbard/internal/yoto"
)

var (
	ErrControlInvalid     = errors.New("invalid player command")
	ErrControlChanged     = errors.New("player state changed")
	ErrControlUnavailable = errors.New("player controls unavailable")
	ErrControlBusy        = errors.New("player command already pending")
	ErrControlUncertain   = errors.New("player command outcome unknown")
)

type ControlRequest struct {
	Action, Revision string
	Level            *int64 // volume_set only: a step 0-16
	Seconds          *int64
	Color            *LightColor
	Start            *yoto.CardSelection
	// Listener is the child a jukebox chose for a card_start, or 0: History saves it as who
	// listened to what the play starts.
	Listener int64
}

// ActionVolumeSet sets an exact volume step, for routines and the tile's volume picker.
// ValidControlAction does not list it: ValidControlRequest checks its level instead.
const ActionVolumeSet = "volume_set"

// ValidControlAction lists the actions a dashboard request may ask for.
func ValidControlAction(action string) bool {
	switch action {
	case "pause", "resume", "stop", "volume_up", "volume_down", "refresh", "sleep_timer", "night_light", "card_start", "card_navigate":
		return true
	default:
		return false
	}
}

// known reports whether a reading arrived in this session. Readings do not
// expire: the player reports every change it makes, and the dashboard tracks
// whether commands register instead of refusing them on age.
func known(at, now time.Time) bool {
	return !at.IsZero() && !now.Before(at)
}

func controlProjection(state State, now time.Time, nonce string) Snapshot {
	view := Project(state, now)
	if nonce == "" {
		return view
	}
	view.CanRefresh = true
	if view.Connection != "online" || state.observations == 0 {
		return view
	}
	view.PlaybackControllable = known(state.card.at, now) && known(state.presence.at, now) &&
		(view.CardPresence == "physical" || view.CardPresence == "remote") && view.CardID != ""
	view.LightControllable = view.Player.Model == "v3" && known(state.observed, now)
	view.CardStartControllable = known(state.observed, now) && view.CardPresence != "alarm"
	if known(state.volume.at, now) && view.Volume != nil {
		step := (*view.Volume*16 + 50) / 100
		view.VolumeStep = &step
	}
	// The process/session nonce prevents old browser requests surviving a restart
	// or reconnect. Data receipts rotate the guard; ACKs and metadata do not.
	body, _ := json.Marshal(struct {
		Nonce       string
		Observation uint64
	}{
		nonce, state.observations,
	})
	hash := sha256.Sum256(body)
	view.ControlRevision = hex.EncodeToString(hash[:])
	return view
}

// PlanControl is pure. Volume targets remain step-limited. Navigation and
// seeking use validated current-card selections with fresh dispatch guards.
func PlanControl(view Snapshot, request ControlRequest) (yoto.Command, error) {
	if !ValidControlRequest(request) || request.Action == "refresh" {
		return yoto.Command{}, ErrControlInvalid
	}
	if view.Connection != "online" || view.ControlRevision == "" {
		return yoto.Command{}, ErrControlUnavailable
	}
	if request.Revision != view.ControlRevision {
		return yoto.Command{}, ErrControlChanged
	}
	switch request.Action {
	case "card_start", "card_navigate":
		if !view.CardStartControllable {
			return yoto.Command{}, ErrControlUnavailable
		}
		if request.Action == "card_navigate" && !navigationAllowed(view, request) {
			return yoto.Command{}, ErrControlUnavailable
		}
		return yoto.CardStart(yoto.CardStartRequest{CardID: request.Start.CardID, ChapterKey: request.Start.ChapterKey, TrackKey: request.Start.TrackKey, SecondsIn: request.Start.SecondsIn})
	case "volume_up", "volume_down":
		return volumeControl(view, request.Action)
	case ActionVolumeSet:
		return yoto.SetVolume(VolumePercent(*request.Level))
	case "pause", "resume", "stop":
		return playbackControl(view, request.Action)
	case "sleep_timer", "night_light":
		return extendedControl(view, request)
	default:
		return yoto.Command{}, ErrControlInvalid
	}
}

func navigationAllowed(view Snapshot, request ControlRequest) bool {
	return view.PlaybackControllable && view.CardID == request.Start.CardID && view.ChapterKey != "" && view.TrackKey != ""
}

func playbackControl(view Snapshot, action string) (yoto.Command, error) {
	if !view.PlaybackControllable {
		return yoto.Command{}, ErrControlUnavailable
	}
	switch action {
	case "pause":
		if view.Playback == "playing" || view.Playback == "unknown" {
			return yoto.Pause(), nil
		}
	case "resume":
		if view.Playback == "paused" || view.Playback == "unknown" {
			return yoto.Resume(), nil
		}
	case "stop":
		if view.Playback != "stopped" {
			return yoto.Stop(), nil
		}
	}
	return yoto.Command{}, ErrControlChanged
}

func volumeControl(view Snapshot, action string) (yoto.Command, error) {
	if view.VolumeStep == nil {
		return yoto.Command{}, ErrControlUnavailable
	}
	delta := int64(1)
	if action == "volume_down" {
		delta = -1
	}
	target := *view.VolumeStep + delta
	if target < 0 || target > 16 {
		return yoto.Command{}, ErrControlChanged
	}
	return yoto.SetVolume(VolumePercent(target))
}

// VolumePercent is the smallest percent the player maps back to step: it takes
// floor(percent x 16 / 100), so a rounded percent lands one step low at 1, 5, 9
// and 13.
func VolumePercent(step int64) int {
	return int((step*100 + 15) / 16)
}
