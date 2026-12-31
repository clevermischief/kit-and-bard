package actor

import "time"

// Snapshot carries current evidence and nullable fresh telemetry. LastCardID is
// historical metadata only. No raw MQTT/source/requestId data reaches the UI.
type Snapshot struct {
	Player                                                  Identity
	ShellColour                                             string
	Connection, Playback, CardPresence                      string
	CardID, LastCardID                                      string
	SlotCardID, ChapterKey                                  string
	TrackKey                                                string
	CardVersion, LastCardVersion                            string
	ChapterTitle, TrackTitle                                string
	Position, Duration, Battery, Volume                     *int64
	Charging                                                *bool
	BatteryObservedAt, ChargingObservedAt, VolumeObservedAt int64
	CardObservedAt                                          int64
	ObservedAt                                              int64
	LastMessageAt                                           int64
	LastUpdateAt                                            int64
	MQTTSession                                             string
	// PlaybackObservedAt only advances on explicit playback reports, never ACKs or telemetry.
	PlaybackObservedAt                     int64
	PlaybackSource, PlaySendID             string
	PlaybackStartedAt, InsertionObservedAt int64
	PositionObservedAt                     int64
	ControlRevision                        string
	PlaybackControllable, CanRefresh       bool
	VolumeStep                             *int64
	// VolumeMax is the player's maximum step in force now (day or night limit).
	VolumeMax *int64
	// DayMode is true in day mode and false in night mode, as the player last reported in a
	// status reply (asked every five minutes), so it is kept as long as the battery.
	DayMode               *bool
	LightControllable     bool
	CardStartControllable bool
	SleepTimerActive      *bool
	SleepTimerSeconds     *int64
	SleepTimerObservedAt  int64
	// StreamingSince is when the player began streaming the current track.
	StreamingSince int64
	// Streaming is the player's fresh streaming flag. Audio tracks can also set it.
	Streaming *bool
	// Power is the headphones, night light and display settings from the last status reply,
	// kept as long as the battery.
	Power           *Power
	PowerObservedAt int64
}

// Project evaluates expiry with injected time; reading a snapshot never renews
// evidence. Per-field clocks prevent an ACK from refreshing unrelated state.
func Project(s State, now time.Time) Snapshot {
	v := Snapshot{Player: s.identity, Connection: "unknown", Playback: "unknown", CardPresence: "unknown", LastCardID: s.lastCard}
	v.LastCardVersion = s.lastCardVersion
	v.MQTTSession = "disconnected"
	if s.session {
		v.MQTTSession = "connected"
	}
	if !s.lastPacket.IsZero() && !now.Before(s.lastPacket) {
		v.LastMessageAt = s.lastPacket.UnixMilli()
		v.Connection = "offline"
		if !s.disconnected && (now.Sub(s.lastPacket) < FreshFor || serviceHears(s, now)) {
			v.Connection = "online"
		}
	}
	if !s.observed.IsZero() && !now.Before(s.observed) {
		v.ObservedAt = s.observed.UnixMilli()
		v.LastUpdateAt = v.ObservedAt
	}
	v.Battery, v.Volume = currentWithin(s.battery, now, BatteryFreshFor), current(s.volume, now)
	v.Charging = currentWithin(s.charging, now, BatteryFreshFor)
	v.VolumeMax = current(s.volumeMax, now)
	v.DayMode = currentWithin(s.dayMode, now, BatteryFreshFor)
	if v.Battery != nil {
		v.BatteryObservedAt = s.battery.at.UnixMilli()
	}
	if v.Charging != nil {
		v.ChargingObservedAt = s.charging.at.UnixMilli()
	}
	if v.Volume != nil {
		v.VolumeObservedAt = s.volume.at.UnixMilli()
	}
	v = projectPower(s, now, v)
	if v.Connection != "online" {
		return v
	}
	v = projectPlayback(s, now, v)
	v = projectSleep(s, now, v)
	v = projectStreaming(s, now, v)
	return projectCard(s, now, v)
}

func projectPlayback(s State, now time.Time, v Snapshot) Snapshot {
	v.SlotCardID = s.slotCard
	if s.origin.card != "" {
		v.PlaybackSource, v.PlaySendID = s.origin.source, s.origin.command
		v.PlaybackStartedAt = s.origin.started.UnixMilli()
		if !s.origin.inserted.IsZero() {
			v.InsertionObservedAt = s.origin.inserted.UnixMilli()
		}
	}
	if fresh(s.playback, now) {
		v.Playback = s.playback.value
		v.PlaybackObservedAt = s.playback.at.UnixMilli()
	}
	return v
}

func projectCard(s State, now time.Time, v Snapshot) Snapshot {
	if !fresh(s.card, now) {
		return v
	}
	if s.card.value == "" {
		if fresh(s.presence, now) && s.presence.value == "none" {
			v.CardPresence = "none"
		}
		return v
	}
	v.CardID = s.card.value
	v.CardObservedAt = s.card.at.UnixMilli()
	v.CardVersion = s.cardVersion
	if fresh(s.presence, now) {
		v.CardPresence = s.presence.value
	}
	if fresh(s.chapterTitle, now) && fresh(s.chapter, now) && s.chapter.value != "" {
		v.ChapterTitle = s.chapterTitle.value
	}
	if fresh(s.chapter, now) {
		v.ChapterKey = s.chapter.value
	}
	if !fresh(s.track, now) || s.track.value == "" {
		return v
	}
	v.TrackKey = s.track.value
	if fresh(s.trackTitle, now) {
		v.TrackTitle = s.trackTitle.value
	}
	v.Position, v.Duration = current(s.position, now), current(s.duration, now)
	if v.Position != nil {
		v.PositionObservedAt = s.position.at.UnixMilli()
	}
	return v
}

func current[T any](r reading[T], now time.Time) *T { return currentWithin(r, now, FreshFor) }

func currentWithin[T any](r reading[T], now time.Time, window time.Duration) *T {
	if !freshWithin(r, now, window) {
		return nil
	}
	value := r.value // A new allocation; callers cannot mutate projection state.
	return &value
}
