package server

import (
	"kitandbard/internal/actor"
	"kitandbard/internal/players"
	"kitandbard/internal/yoto"
)

// ProjectPlayer adapts pure state to the public contract. Titles come from the
// caller's local metadata; a card ID or track title is never guessed as a title.
func ProjectPlayer(s actor.Snapshot, titles map[string]string) PlayerView {
	activeCard, chapter, track := "", "", ""
	if (s.CardPresence == "physical" || s.CardPresence == "remote") && yoto.ValidCardID(s.CardID) {
		activeCard, chapter, track = s.CardID, s.ChapterKey, s.TrackKey
	}
	displayCard := activeCard
	if s.Connection == "online" && s.Playback == "playing" && s.CardPresence != "alarm" && yoto.ValidCardID(s.CardID) {
		displayCard = s.CardID
	}
	lastCard := ""
	if yoto.ValidCardID(s.LastCardID) {
		lastCard = s.LastCardID
	}
	return PlayerView{
		LastCardID:    lastCard,
		LastMessageAt: s.LastMessageAt,
		LastUpdateAt:  s.LastUpdateAt, MQTTSession: s.MQTTSession,
		DisplayCardID: displayCard, ActiveCardID: activeCard, ActiveChapterKey: chapter, ActiveTrackKey: track, CardStartControllable: s.CardStartControllable,
		ID: s.Player.ID, Name: s.Player.Name, Model: s.Player.Model, Firmware: s.Player.Firmware,
		ShellColour: players.ShellColour(s.ShellColour),
		Connection:  s.Connection, Playback: s.Playback, CardPresence: s.CardPresence,
		CardTitle: cardTitle(titles, s.CardID), LastCard: cardTitle(titles, s.LastCardID), TrackTitle: s.TrackTitle,
		ChapterTitle: s.ChapterTitle, SlotCardTitle: cardTitle(titles, s.SlotCardID), CardInserted: s.Connection == "online" && s.SlotCardID != "",
		Position: s.Position, Duration: s.Duration, PositionObservedAt: s.PositionObservedAt,
		Battery: s.Battery, Charging: s.Charging, Volume: s.Volume, ObservedAt: s.ObservedAt,
		HeadphoneConnection: headphoneConnection(s),
		ControlRevision:     s.ControlRevision, PlaybackControllable: s.PlaybackControllable,
		CanRefresh: s.CanRefresh, VolumeStep: s.VolumeStep, VolumeMax: s.VolumeMax, DayMode: s.DayMode,
		LightControllable: s.LightControllable, SleepTimerActive: s.SleepTimerActive,
		SleepTimerSeconds: s.SleepTimerSeconds, SleepTimerObservedAt: s.SleepTimerObservedAt,
		StreamingSince: s.StreamingSince,
	}
}

// Only a current report can identify a connection. Both plugs may be reported together.
func headphoneConnection(s actor.Snapshot) string {
	if s.Connection != "online" || s.Power == nil {
		return ""
	}
	wired, bluetooth := s.Power.Headphones, s.Power.Bluetooth
	switch {
	case wired != nil && *wired:
		if bluetooth != nil && *bluetooth {
			return "both"
		}
		return "wired"
	case bluetooth != nil && *bluetooth:
		return "bluetooth"
	case wired != nil && bluetooth != nil:
		return "none"
	default:
		return ""
	}
}

// DecoratePlayer adds display metadata without renewing any player evidence.
func DecoratePlayer(view *PlayerView, s actor.Snapshot, metadata map[string]*yoto.CardPresentation) {
	if last := metadata[view.LastCardID]; last != nil {
		view.LastCoverURL = yoto.SafeArtworkURL(last.CoverURL)
	}
	if s.Connection != "online" {
		return
	}
	if card := metadata[s.CardID]; card != nil {
		view.CoverURL = yoto.SafeArtworkURL(card.CoverURL)
		icon, web := card.IconSource(s.ChapterKey, s.TrackKey)
		view.IconURL = yoto.SafeArtworkURL(icon)
		if web {
			view.IconURL = WebIconPath(s.CardID, s.ChapterKey, s.TrackKey)
		}
		view.Stream = card.Stream(s.ChapterKey, s.TrackKey)
		view.ChapterLabel = card.Label(s.ChapterKey, s.TrackKey)
		for index, key := range card.ChapterKeys {
			if key != "" && key == s.ChapterKey {
				view.ChapterNumber = int64(index + 1)
				break
			}
		}
	}
	if card := metadata[s.SlotCardID]; card != nil {
		view.SlotCoverURL = yoto.SafeArtworkURL(card.CoverURL)
	}
}

// MaskPlayerGifts leaves playback controls available while omitting gift identity.
func MaskPlayerGifts(view *PlayerView, snapshot actor.Snapshot, hidden func(string) bool) {
	if hidden(snapshot.SlotCardID) {
		view.SlotCardTitle, view.SlotCoverURL = "", ""
	}
	if hidden(snapshot.LastCardID) {
		view.LastCard, view.LastCardID, view.LastCoverURL = "", "", ""
	}
	if hidden(snapshot.CardID) {
		view.DisplayCardID, view.ActiveCardID, view.ActiveChapterKey, view.ActiveTrackKey = "", "", "", ""
		view.CardTitle, view.ChapterTitle, view.TrackTitle, view.ChapterLabel = "", "", "", ""
		view.CoverURL, view.IconURL, view.ChapterNumber = "", "", 0
		view.Session = nil
	}
}

func cardTitle(titles map[string]string, id string) string {
	if id == "" {
		return ""
	}
	return titles[id]
}
