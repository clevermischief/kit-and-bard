// Package battery records passive telemetry without predicting offline activity.
package battery

import "errors"

const ReportLimit = 50000
const PendingLimit = 4096

var ErrInvalid = errors.New("invalid battery settings")
var ErrConflict = errors.New("battery settings changed")
var ErrConfirmation = errors.New("shorter battery retention requires confirmation")
var ErrTooLarge = errors.New("battery report too large")

type BatteryConfig struct {
	Revision      int64 `json:"revision"`
	Enabled       bool  `json:"enabled"`
	RetentionDays int   `json:"retention_days"`
	CardContext   bool  `json:"card_context"`
}

type BatteryConfigChange struct {
	Config            BatteryConfig `json:"config"`
	ConfirmShortening bool          `json:"confirm_shortening"`
}

func (c BatteryConfig) Validate() error {
	if c.Revision < 1 || c.Revision >= 9007199254740991 || c.RetentionDays < 1 || c.RetentionDays > 3650 {
		return ErrInvalid
	}
	return nil
}

type BatterySample struct {
	PlayerID   string `json:"player_id"`
	SessionID  string `json:"session_id"`
	At         int64  `json:"at"`
	Battery    *int64 `json:"battery"`
	Charging   *bool  `json:"charging"`
	Volume     *int64 `json:"volume"`
	BatteryAt  int64  `json:"battery_at"`
	ChargingAt int64  `json:"charging_at"`
	VolumeAt   int64  `json:"volume_at"`
	CardID     string `json:"card_id"`
	CardTitle  string `json:"card_title"`
	Playback   string `json:"playback"`
	CardAt     int64  `json:"card_at"`
	PlaybackAt int64  `json:"playback_at"`
	GapBefore  bool   `json:"gap_before"`
	// Conditions is what else was using power at the reading.
	Conditions        BatteryConditions `json:"conditions"`
	RecordingRevision int64             `json:"-"`
	PolicyRevision    int64             `json:"-"`
}

type Filter struct {
	PlayerID                     string
	From, To, Now, HistoryCutoff int64
}

type BatterySummary struct {
	Samples             int   `json:"samples"`
	BatteryReadings     int   `json:"battery_readings"`
	ChargingReadings    int   `json:"charging_readings"`
	PairedObservationMS int64 `json:"paired_observation_ms"`
	UncoveredMS         int64 `json:"uncovered_ms"`
	Gaps                int   `json:"gaps"`
}

type BatteryReport struct {
	Config  BatteryConfig   `json:"config"`
	Samples []BatterySample `json:"samples"`
	Summary BatterySummary  `json:"summary"`
	From    int64           `json:"from"`
	To      int64           `json:"to"`
}

type Batch struct {
	Samples               []BatterySample
	Cutoff, ContextCutoff int64
	Prune                 bool
}
