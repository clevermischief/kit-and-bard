package instanceexport

type BatterySettingsRecord struct {
	Enabled       bool  `json:"enabled"`
	RetentionDays int64 `json:"retention_days"`
	CardContext   bool  `json:"card_context"`
}

// Battery export intentionally excludes all listening context, independently of
// its recording opt-in. A future context export needs its own reviewed section.
type BatteryRecord struct {
	ID         string `json:"id"`
	PlayerID   string `json:"player_id"`
	PlayerName string `json:"player_name"`
	SessionID  string `json:"session_id"`
	At         int64  `json:"at"`
	Battery    *int64 `json:"battery"`
	Charging   *bool  `json:"charging"`
	Volume     *int64 `json:"volume"`
	BatteryAt  int64  `json:"battery_at"`
	ChargingAt int64  `json:"charging_at"`
	VolumeAt   int64  `json:"volume_at"`
}
