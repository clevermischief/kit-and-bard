package server

import (
	"context"
	"crypto/subtle"
	"encoding/hex"
	"io"
	"net/http"
	"time"

	"kitandbard/internal/storage"
)

const dataTokenTTL = 10 * time.Minute

// DataPrivacySource is the consumer-owned storage capability for privacy counts,
// selective deletion, and Forget a player.
type DataPrivacySource interface {
	PrivacySummary(context.Context) (storage.PrivacyCounts, error)
	DeleteHistory(context.Context, string) (int64, error)
	DeleteBattery(context.Context, string) (int64, error)
	PreviewForgetPlayer(context.Context, string) (storage.ForgetPlayerReport, bool, error)
	ForgetPlayer(context.Context, string) (storage.ForgetPlayerReport, bool, error)
}

// DataPrivacyOptions wires optional privacy, deletion, and reset dependencies.
type DataPrivacyOptions struct {
	Store            DataPrivacySource
	ClearArtwork     func(context.Context) (int, int64, error)
	CountSnapshots   func(context.Context, string) (int, error)
	ForgetSnapshots  func(context.Context, string) (int, error)
	HistoryRetention func(context.Context) int
	CheckReset       func(context.Context) error
	StageReset       func(context.Context, time.Time) error
	RequestShutdown  func()
}

// DataSummaryItem reports counts, oldest timestamp, bytes, and retention for one data category.
type DataSummaryItem struct {
	Kind          string `json:"kind"`
	Count         int64  `json:"count"`
	OldestAt      int64  `json:"oldest_at"`
	Bytes         int64  `json:"bytes"`
	RetentionDays int    `json:"retention_days"`
}

// DataSummaryPlayer summarizes one known player's local record counts without contents.
type DataSummaryPlayer struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Model         string `json:"model"`
	HistoryCount  int64  `json:"history_count"`
	BatteryCount  int64  `json:"battery_count"`
	BookmarkCount int64  `json:"bookmark_count"`
	SnapshotCount int    `json:"snapshot_count"`
}

// DataSummary powers Settings › Privacy and Settings › Delete and reset.
type DataSummary struct {
	Modules              []string            `json:"modules"`
	HistoryRetentionDays int                 `json:"history_retention_days"`
	BatteryRetentionDays int                 `json:"battery_retention_days"`
	BatteryEnabled       bool                `json:"battery_enabled"`
	StudioMediaEnabled   bool                `json:"studio_media_enabled"`
	Items                []DataSummaryItem   `json:"items"`
	Players              []DataSummaryPlayer `json:"players"`
}

// DataDeletePreviewRequest asks for a deletion preview and single-use confirmation token.
type DataDeletePreviewRequest struct {
	Kind     string `json:"kind"`
	PlayerID string `json:"player_id"`
}

// DataDeletePreview describes what a selective deletion will remove.
type DataDeletePreview struct {
	Kind       string `json:"kind"`
	PlayerID   string `json:"player_id"`
	PlayerName string `json:"player_name"`
	Count      int64  `json:"count"`
	OldestAt   int64  `json:"oldest_at"`
	Bytes      int64  `json:"bytes"`
	Token      string `json:"token"`
}

// DataDeleteRequest confirms a previewed selective deletion using its single-use token.
type DataDeleteRequest struct {
	Token string `json:"token"`
}

// DataDeleteResult reports completed deletion counts.
type DataDeleteResult struct {
	OK       bool   `json:"ok"`
	Kind     string `json:"kind"`
	PlayerID string `json:"player_id"`
	Deleted  int64  `json:"deleted"`
	Bytes    int64  `json:"bytes"`
}

// ForgetPlayerPreviewRequest asks to preview forgetting one player.
type ForgetPlayerPreviewRequest struct {
	PlayerID string `json:"player_id"`
}

// ForgetPlayerPreview lists every local count tied to a player and issues a single-use token.
type ForgetPlayerPreview struct {
	PlayerID      string `json:"player_id"`
	Name          string `json:"name"`
	Model         string `json:"model"`
	HistoryCount  int64  `json:"history_count"`
	BatteryCount  int64  `json:"battery_count"`
	BookmarkCount int64  `json:"bookmark_count"`
	SnapshotCount int    `json:"snapshot_count"`
	ListenerLinks int64  `json:"listener_links"`
	RoutineLinks  int64  `json:"routine_links"`
	APIKeyLinks   int64  `json:"api_key_links"`
	Token         string `json:"token"`
}

// ForgetPlayerRequest confirms forgetting a player with its single-use preview token.
type ForgetPlayerRequest struct {
	Token string `json:"token"`
}

// ForgetPlayerResult confirms the forgotten player and removed private snapshot files.
type ForgetPlayerResult struct {
	OK               bool   `json:"ok"`
	PlayerID         string `json:"player_id"`
	Name             string `json:"name"`
	RemovedSnapshots int    `json:"removed_snapshots"`
}

// ResetDataRequest requires the exact confirmation phrase before clearing Yoto/household data.
type ResetDataRequest struct {
	Phrase string `json:"phrase"`
}

// ResetDataResult confirms reset staging and whether the server is shutting down to restart.
type ResetDataResult struct {
	OK         bool `json:"ok"`
	Restarting bool `json:"restarting"`
}

type dataActionToken struct {
	action   string // "delete" or "forget"
	kind     string
	playerID string
	expires  time.Time
}

func (a *accountHandlers) dataSummary(w http.ResponseWriter, r *http.Request) {
	if a.opts.DataPrivacy.Store == nil {
		apiError(w, http.StatusServiceUnavailable, "data_privacy_unavailable")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	counts, err := a.opts.DataPrivacy.Store.PrivacySummary(ctx)
	if err != nil {
		a.logger.WarnContext(ctx, "privacy summary failed", "err", err)
		apiError(w, http.StatusServiceUnavailable, "data_privacy_unavailable")
		return
	}
	replyJSON(w, http.StatusOK, a.buildDataSummary(ctx, counts))
}

func (a *accountHandlers) buildDataSummary(ctx context.Context, counts storage.PrivacyCounts) DataSummary {
	historyDays := a.historyRetentionDays(ctx)
	items := a.buildBaseSummaryItems(counts)
	players := make([]DataSummaryPlayer, 0, len(counts.Players))
	if a.opts.Modules.Players() {
		items = append(items, playerSummaryItems(counts, historyDays)...)
		players = a.buildPlayerSummaries(ctx, counts.Players)
	}
	if a.opts.Modules.Studio() {
		items = append(items, studioSummaryItems(counts)...)
	}
	return DataSummary{
		Modules:              a.opts.Modules.Names(),
		HistoryRetentionDays: historyDays,
		BatteryRetentionDays: counts.BatteryRetention,
		BatteryEnabled:       counts.BatteryEnabled,
		StudioMediaEnabled:   a.opts.Support.StudioMedia,
		Items:                items,
		Players:              players,
	}
}

func (a *accountHandlers) historyRetentionDays(ctx context.Context) int {
	if !a.opts.Modules.Players() {
		return 0
	}
	if a.opts.DataPrivacy.HistoryRetention != nil {
		if configured := a.opts.DataPrivacy.HistoryRetention(ctx); configured > 0 {
			return configured
		}
	}
	return 365
}

func (a *accountHandlers) buildBaseSummaryItems(counts storage.PrivacyCounts) []DataSummaryItem {
	items := make([]DataSummaryItem, 0, 12)
	items = append(items, DataSummaryItem{Kind: "library", Count: counts.LibraryCards})
	if counts.CardAnnotations > 0 || a.opts.Modules.Players() {
		items = append(items, DataSummaryItem{Kind: "annotations", Count: counts.CardAnnotations})
	}
	if a.opts.Artwork != nil {
		art := a.opts.Artwork.Status()
		items = append(items, DataSummaryItem{Kind: "artwork", Count: int64(art.Ready), Bytes: art.Bytes})
	}
	return items
}

func playerSummaryItems(counts storage.PrivacyCounts, historyDays int) []DataSummaryItem {
	return []DataSummaryItem{
		{Kind: "players", Count: counts.PlayersCount},
		{Kind: "history", Count: counts.HistoryCount, OldestAt: counts.HistoryOldest, RetentionDays: historyDays},
		{Kind: "battery", Count: counts.BatteryCount, OldestAt: counts.BatteryOldest, RetentionDays: counts.BatteryRetention},
		{Kind: "bookmarks", Count: counts.BookmarkCount},
		{Kind: "listeners", Count: counts.ListenerCount},
		{Kind: "routines", Count: counts.RoutineCount},
		{Kind: "jukeboxes", Count: counts.APIKeyCount},
		{Kind: "alerts", Count: counts.AlertChannelCount},
		{Kind: "commands", Count: counts.CommandLogCount},
	}
}

func studioSummaryItems(counts storage.PrivacyCounts) []DataSummaryItem {
	return []DataSummaryItem{
		{Kind: "studio_drafts", Count: counts.StudioDrafts},
		{Kind: "studio_drawings", Count: counts.StudioDrawings},
		{Kind: "studio_covers", Count: counts.StudioCovers},
		{Kind: "studio_services", Count: counts.StudioServices},
		{Kind: "studio_media", Count: counts.StudioMediaCount, OldestAt: counts.StudioMediaOldest, Bytes: counts.StudioMediaBytes},
	}
}

func (a *accountHandlers) buildPlayerSummaries(ctx context.Context, rows []storage.PrivacyPlayerCounts) []DataSummaryPlayer {
	out := make([]DataSummaryPlayer, 0, len(rows))
	for _, p := range rows {
		out = append(out, DataSummaryPlayer{
			ID:            p.ID,
			Name:          p.Name,
			Model:         p.Model,
			HistoryCount:  p.HistoryCount,
			BatteryCount:  p.BatteryCount,
			BookmarkCount: p.BookmarkCount,
			SnapshotCount: a.playerSnapshotCount(ctx, p.ID),
		})
	}
	return out
}

func (a *accountHandlers) playerSnapshotCount(ctx context.Context, id string) int {
	if a.opts.DataPrivacy.CountSnapshots == nil {
		return 0
	}
	n, err := a.opts.DataPrivacy.CountSnapshots(ctx, id)
	if err != nil {
		return 0
	}
	return n
}

func (a *accountHandlers) issueDataToken(action, kind, playerID string) (string, bool) {
	buf := make([]byte, 24)
	if _, err := io.ReadFull(a.opts.Random, buf); err != nil {
		return "", false
	}
	token := hex.EncodeToString(buf)
	a.mu.Lock()
	defer a.mu.Unlock()
	now := a.opts.Now()
	for k, existing := range a.dataTokens {
		if !now.Before(existing.expires) {
			delete(a.dataTokens, k)
		}
	}
	if len(a.dataTokens) >= 32 {
		return "", false
	}
	a.dataTokens[token] = dataActionToken{
		action:   action,
		kind:     kind,
		playerID: playerID,
		expires:  now.Add(dataTokenTTL),
	}
	return token, true
}

func (a *accountHandlers) consumeDataToken(token, wantAction string) (dataActionToken, bool) {
	if token == "" {
		return dataActionToken{}, false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	now := a.opts.Now()
	var matchedKey string
	var matched dataActionToken
	for k, entry := range a.dataTokens {
		if !now.Before(entry.expires) {
			delete(a.dataTokens, k)
			continue
		}
		if subtle.ConstantTimeCompare([]byte(k), []byte(token)) == 1 && entry.action == wantAction {
			matchedKey = k
			matched = entry
		}
	}
	if matchedKey == "" {
		return dataActionToken{}, false
	}
	delete(a.dataTokens, matchedKey)
	return matched, true
}
