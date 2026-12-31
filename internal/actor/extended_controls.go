package actor

import (
	"time"

	"kitandbard/internal/yoto"
)

// LightColor is a requested colour, never a reported colour or persisted state.
type LightColor struct {
	Red   int64 `json:"r"`
	Green int64 `json:"g"`
	Blue  int64 `json:"b"`
}

// ValidControlRequest rejects parameters belonging to a different action too.
func ValidControlRequest(request ControlRequest) bool {
	// Only a card start names a listener: the child a jukebox chose.
	if request.Listener < 0 || request.Listener != 0 && request.Action != "card_start" {
		return false
	}
	if request.Action == ActionVolumeSet {
		return validExactVolume(request)
	}
	return request.Level == nil && validDashboardRequest(request)
}

func validDashboardRequest(request ControlRequest) bool {
	if !ValidControlAction(request.Action) {
		return false
	}
	if request.Start != nil && request.Action != "card_start" && request.Action != "card_navigate" {
		return false
	}
	switch request.Action {
	case "card_start":
		return validCardSelection(request)
	case "card_navigate":
		return validNavigationSelection(request)
	case "sleep_timer":
		return request.Color == nil && request.Seconds != nil && *request.Seconds >= 0 && *request.Seconds <= 43200
	case "night_light":
		return request.Seconds == nil && request.Color != nil && validLightColor(*request.Color)
	default:
		return request.Seconds == nil && request.Color == nil
	}
}

func validExactVolume(request ControlRequest) bool {
	return request.Level != nil && *request.Level >= 0 && *request.Level <= 16 &&
		request.Seconds == nil && request.Color == nil && request.Start == nil
}

func validNavigationSelection(request ControlRequest) bool {
	return validCardSelection(request) && request.Start.ChapterKey != "" && request.Start.TrackKey != ""
}

func validCardSelection(request ControlRequest) bool {
	if request.Start == nil || request.Color != nil || request.Seconds != nil || len(request.Start.Revision) != 64 {
		return false
	}
	if request.Start.SecondsIn != nil && (*request.Start.SecondsIn < 0 || *request.Start.SecondsIn > 31536000 || request.Start.ChapterKey == "" || request.Start.TrackKey == "") {
		return false
	}
	_, err := yoto.CardStart(yoto.CardStartRequest{CardID: request.Start.CardID, ChapterKey: request.Start.ChapterKey, TrackKey: request.Start.TrackKey, SecondsIn: request.Start.SecondsIn})
	return err == nil && (request.Start.TrackKey == "" || request.Start.ChapterKey != "")
}

func validLightColor(color LightColor) bool {
	return color.Red >= 0 && color.Red <= 255 && color.Green >= 0 && color.Green <= 255 && color.Blue >= 0 && color.Blue <= 255
}

func extendedControl(view Snapshot, request ControlRequest) (yoto.Command, error) {
	if request.Action == "night_light" {
		// Unknown/new models stay gated until their capabilities are verified.
		if !view.LightControllable || view.Player.Model != "v3" {
			return yoto.Command{}, ErrControlUnavailable
		}
		color := request.Color
		return yoto.SetAmbient(view.Player.Model, uint8(color.Red), uint8(color.Green), uint8(color.Blue))
	}
	if !view.PlaybackControllable {
		return yoto.Command{}, ErrControlUnavailable
	}
	return yoto.SetSleepTimer(time.Duration(*request.Seconds) * time.Second)
}
