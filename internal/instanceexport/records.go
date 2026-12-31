package instanceexport

// Version-one record schemas are independent of runtime structs. Adding a field
// to a runtime type must never silently add it to a private household export.
type RetentionRecord struct {
	HistoryRetentionDays int `json:"history_retention_days"`
}

type DiagnosticsRecord struct {
	Enabled         bool     `json:"enabled"`
	IntervalMinutes int      `json:"interval_minutes"`
	Resolvers       []string `json:"resolvers"`
	Notices         bool     `json:"notices"`
	QuietStart      int      `json:"quiet_start"`
	QuietEnd        int      `json:"quiet_end"`
}

type PlayerPreferenceRecord struct {
	PlayerID      string `json:"player_id"`
	Name          string `json:"name"`
	ProductType   string `json:"product_type"`
	Alias         string `json:"alias"`
	SortOrder     int64  `json:"sort_order"`
	ShellColour   string `json:"shell_colour"`
	HistoryPaused bool   `json:"history_paused"`
}

// CardPreferenceRecord is the retained schema-one compatibility shape.
type CardPreferenceRecord struct {
	CardID           string `json:"card_id"`
	Title            string `json:"title"`
	Pinned           bool   `json:"pinned"`
	Notes            string `json:"notes"`
	Visibility       string `json:"visibility"`
	RememberPosition bool   `json:"remember_position"`
	VersionGroup     string `json:"version_group"`
	SeriesMode       string `json:"series_mode"`
	SeriesTitle      string `json:"series_title"`
	SeriesPosition   *int64 `json:"series_position"`
}

type LibraryPreferenceRecord struct {
	CardID         string `json:"card_id"`
	Title          string `json:"title"`
	Pinned         bool   `json:"pinned"`
	Notes          string `json:"notes"`
	Visibility     string `json:"visibility"`
	VersionGroup   string `json:"version_group"`
	SeriesMode     string `json:"series_mode"`
	SeriesTitle    string `json:"series_title"`
	SeriesPosition *int64 `json:"series_position"`
}

type RememberSettingRecord struct {
	CardID           string `json:"card_id"`
	Title            string `json:"title"`
	RememberPosition bool   `json:"remember_position"`
}

type LibraryRecord struct {
	CardID    string `json:"card_id"`
	Title     string `json:"title"`
	Author    string `json:"author"`
	Series    string `json:"series"`
	Kind      string `json:"kind"`
	Duration  *int64 `json:"duration"`
	AddedAt   *int64 `json:"added_at"`
	ChangedAt *int64 `json:"changed_at"`
}

type HistoryRecord struct {
	ID           string `json:"id"`
	PlayerID     string `json:"player_id"`
	PlayerName   string `json:"player_name"`
	ProductType  string `json:"product_type"`
	CardID       string `json:"card_id"`
	CardTitle    string `json:"card_title"`
	ChapterKey   string `json:"chapter_key"`
	TrackKey     string `json:"track_key"`
	ChapterTitle string `json:"chapter_title"`
	TrackTitle   string `json:"track_title"`
	StartedAt    int64  `json:"started_at"`
	EndedAt      int64  `json:"ended_at"`
}

type BookmarkRecord struct {
	ID           string `json:"id"`
	CardID       string `json:"card_id"`
	CardTitle    string `json:"card_title"`
	PlayerID     string `json:"player_id"`
	PlayerName   string `json:"player_name"`
	ProductType  string `json:"product_type"`
	ChapterKey   string `json:"chapter_key"`
	TrackKey     string `json:"track_key"`
	ChapterTitle string `json:"chapter_title"`
	TrackTitle   string `json:"track_title"`
	Position     int64  `json:"position"`
	ObservedAt   int64  `json:"observed_at"`
}
