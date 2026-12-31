package storage

import (
	"context"
	"database/sql"
	"errors"

	"kitandbard/internal/storage/librarydb"
	"kitandbard/internal/storage/playersdb"
	"kitandbard/internal/storage/studiodb"
)

// PrivacyPlayerCounts summarizes per-player record counts for selective deletion and Forget a player.
type PrivacyPlayerCounts struct {
	ID            string
	Name          string
	Model         string
	HistoryCount  int64
	HistoryOldest int64
	BatteryCount  int64
	BatteryOldest int64
	BookmarkCount int64
}

// PrivacyCounts aggregates live counts and oldest timestamps across open stores without returning contents.
type PrivacyCounts struct {
	LibraryCards      int64
	CardAnnotations   int64
	CardPhotos        int64
	PlayersCount      int64
	HistoryCount      int64
	HistoryOldest     int64
	BatteryCount      int64
	BatteryOldest     int64
	BatteryEnabled    bool
	BatteryRetention  int
	BookmarkCount     int64
	ListenerCount     int64
	RoutineCount      int64
	APIKeyCount       int64
	AlertChannelCount int64
	CommandLogCount   int64
	StudioDrafts      int64
	StudioDrawings    int64
	StudioCovers      int64
	StudioServices    int64
	StudioMediaCount  int64
	StudioMediaBytes  int64
	StudioMediaOldest int64
	Players           []PrivacyPlayerCounts
}

// ForgetPlayerReport records the affected counts when previewing or forgetting a player.
type ForgetPlayerReport struct {
	PlayerID      string
	Name          string
	Model         string
	HistoryCount  int64
	BatteryCount  int64
	BookmarkCount int64
	ListenerLinks int64
	RoutineLinks  int64
	APIKeyLinks   int64
}

// PrivacySummary reads live counts and oldest timestamps across every open store in the runtime.
func (r *Runtime) PrivacySummary(ctx context.Context) (PrivacyCounts, error) {
	if r == nil {
		return PrivacyCounts{}, errors.New("storage runtime unavailable")
	}
	var out PrivacyCounts
	if err := r.fillLibrarySummary(ctx, &out); err != nil {
		return out, err
	}
	if err := r.fillPlayersSummary(ctx, &out); err != nil {
		return out, err
	}
	if err := r.fillStudioSummary(ctx, &out); err != nil {
		return out, err
	}
	return out, nil
}

func (r *Runtime) fillLibrarySummary(ctx context.Context, out *PrivacyCounts) error {
	if r.Library == nil {
		return nil
	}
	q := librarydb.New(r.Library.tenant.read)
	var err error
	if out.LibraryCards, err = q.CountPrivacyLibraryCards(ctx); err != nil {
		return err
	}
	if out.CardAnnotations, err = q.CountPrivacyCardAnnotations(ctx); err != nil {
		return err
	}
	out.CardPhotos, err = q.CountPrivacyCardPhotos(ctx)
	return err
}

func (r *Runtime) fillPlayersSummary(ctx context.Context, out *PrivacyCounts) error {
	if r.Players == nil {
		return nil
	}
	q := playersdb.New(r.Players.tenant.read)
	var err error
	if out.PlayersCount, err = q.CountPrivacyPlayers(ctx); err != nil {
		return err
	}
	hist, err := q.PrivacyHistorySummary(ctx)
	if err != nil {
		return err
	}
	out.HistoryCount, out.HistoryOldest = hist.Count, hist.Oldest
	batt, err := q.PrivacyBatterySummary(ctx)
	if err != nil {
		return err
	}
	out.BatteryCount, out.BatteryOldest = batt.Count, batt.Oldest
	if battCfg, cfgErr := q.BatteryConfig(ctx); cfgErr == nil {
		out.BatteryEnabled = battCfg.Enabled != 0
		out.BatteryRetention = int(battCfg.RetentionDays)
	}
	if err := fillPlayerFeatureCounts(ctx, q, out); err != nil {
		return err
	}
	return fillPerPlayerCounts(ctx, q, out)
}

func fillPlayerFeatureCounts(ctx context.Context, q *playersdb.Queries, out *PrivacyCounts) error {
	var err error
	if out.BookmarkCount, err = q.CountPrivacyBookmarks(ctx); err != nil {
		return err
	}
	if out.ListenerCount, err = q.CountPrivacyListeners(ctx); err != nil {
		return err
	}
	if out.RoutineCount, err = q.CountPrivacyRoutines(ctx); err != nil {
		return err
	}
	if out.APIKeyCount, err = q.CountPrivacyAPIKeys(ctx); err != nil {
		return err
	}
	if out.AlertChannelCount, err = q.CountPrivacyNotifyChannels(ctx); err != nil {
		return err
	}
	out.CommandLogCount, err = q.CountPrivacyCommandLog(ctx)
	return err
}

func fillPerPlayerCounts(ctx context.Context, q *playersdb.Queries, out *PrivacyCounts) error {
	rows, err := q.ListPrivacyPlayers(ctx)
	if err != nil {
		return err
	}
	out.Players = make([]PrivacyPlayerCounts, 0, len(rows))
	for _, row := range rows {
		label := row.Alias
		if label == "" {
			label = row.Name
		}
		item := PrivacyPlayerCounts{ID: row.DeviceID, Name: label, Model: row.ProductType}
		h, err := q.PrivacyHistorySummaryForPlayer(ctx, row.DeviceID)
		if err != nil {
			return err
		}
		item.HistoryCount, item.HistoryOldest = h.Count, h.Oldest
		b, err := q.PrivacyBatterySummaryForPlayer(ctx, row.DeviceID)
		if err != nil {
			return err
		}
		item.BatteryCount, item.BatteryOldest = b.Count, b.Oldest
		if item.BookmarkCount, err = q.CountPrivacyBookmarksForPlayer(ctx, row.DeviceID); err != nil {
			return err
		}
		out.Players = append(out.Players, item)
	}
	return nil
}

func (r *Runtime) fillStudioSummary(ctx context.Context, out *PrivacyCounts) error {
	if r.Studio == nil {
		return nil
	}
	q := studiodb.New(r.Studio.tenant.read)
	var err error
	if out.StudioDrafts, err = q.CountPrivacyStudioDrafts(ctx); err != nil {
		return err
	}
	if out.StudioDrawings, err = q.CountPrivacyPixelDrawings(ctx); err != nil {
		return err
	}
	if out.StudioCovers, err = q.CountPrivacyStudioCovers(ctx); err != nil {
		return err
	}
	if out.StudioServices, err = q.CountPrivacyConnectedServices(ctx); err != nil {
		return err
	}
	media, err := q.PrivacyStudioMediaSummary(ctx)
	if err != nil {
		return err
	}
	out.StudioMediaCount, out.StudioMediaBytes, out.StudioMediaOldest = media.Count, media.Bytes, media.Oldest
	return nil
}

// DeleteHistory removes listening history (all or one player's) in one transaction and vacuums.
func (r *Runtime) DeleteHistory(ctx context.Context, playerID string) (int64, error) {
	if r == nil || r.Players == nil {
		return 0, errors.New("players storage unavailable")
	}
	var deleted int64
	err := runWriteTx(ctx, r.Players.tenant.write, func(tx *sql.Tx) error {
		q := playersdb.New(tx)
		if err := q.FenceDeletedHistory(ctx, playerID); err != nil {
			return err
		}
		var txErr error
		if playerID == "" {
			deleted, txErr = deleteAllHistoryTx(ctx, q)
			return txErr
		}
		deleted, txErr = deletePlayerHistoryTx(ctx, q, playerID)
		return txErr
	})
	if err != nil {
		return 0, err
	}
	_, err = r.Players.tenant.write.ExecContext(ctx, mustSQL("sql/vacuum.sql"))
	return deleted, err
}

func deleteAllHistoryTx(ctx context.Context, q *playersdb.Queries) (int64, error) {
	if err := q.DeleteAllPrivacyHistoryListenerLinks(ctx); err != nil {
		return 0, err
	}
	if err := q.DeleteAllPrivacyHistoryListeners(ctx); err != nil {
		return 0, err
	}
	if err := q.DeleteAllPrivacyHistoryPlaySends(ctx); err != nil {
		return 0, err
	}
	n, err := q.DeleteAllPrivacyListeningHistory(ctx)
	if err != nil {
		return 0, err
	}
	if err := q.DeleteAllPrivacyListeningDays(ctx); err != nil {
		return 0, err
	}
	return n, q.DeleteAllPrivacyListeningFinishes(ctx)
}

func deletePlayerHistoryTx(ctx context.Context, q *playersdb.Queries, playerID string) (int64, error) {
	if err := q.DeletePrivacyHistoryPlaySendsForPlayer(ctx, playerID); err != nil {
		return 0, err
	}
	n, err := q.DeletePrivacyListeningHistoryForPlayer(ctx, playerID)
	if err != nil {
		return 0, err
	}
	if err := q.DeletePrivacyListeningDaysForPlayer(ctx, playerID); err != nil {
		return 0, err
	}
	return n, q.DeletePrivacyListeningFinishesForPlayer(ctx, playerID)
}

// DeleteBattery removes battery readings (all or one player's) in one transaction and vacuums.
func (r *Runtime) DeleteBattery(ctx context.Context, playerID string) (int64, error) {
	if r == nil || r.Players == nil {
		return 0, errors.New("players storage unavailable")
	}
	var deleted int64
	err := runWriteTx(ctx, r.Players.tenant.write, func(tx *sql.Tx) error {
		q := playersdb.New(tx)
		var txErr error
		if playerID == "" {
			deleted, txErr = q.DeleteAllPrivacyBatteryLog(ctx)
			return txErr
		}
		deleted, txErr = q.DeletePrivacyBatteryLogForPlayer(ctx, playerID)
		return txErr
	})
	if err != nil {
		return 0, err
	}
	_, err = r.Players.tenant.write.ExecContext(ctx, mustSQL("sql/vacuum.sql"))
	return deleted, err
}

// PreviewForgetPlayer counts every local record tied to one player without modifying storage.
func (r *Runtime) PreviewForgetPlayer(ctx context.Context, playerID string) (ForgetPlayerReport, bool, error) {
	if r == nil || r.Players == nil {
		return ForgetPlayerReport{}, false, errors.New("players storage unavailable")
	}
	q := playersdb.New(r.Players.tenant.read)
	report, found, err := findPrivacyPlayer(ctx, q, playerID)
	if err != nil || !found {
		return report, found, err
	}
	if err := fillForgetPlayerCounts(ctx, q, playerID, &report); err != nil {
		return report, false, err
	}
	return report, true, nil
}

func findPrivacyPlayer(ctx context.Context, q *playersdb.Queries, playerID string) (ForgetPlayerReport, bool, error) {
	players, err := q.ListPrivacyPlayers(ctx)
	if err != nil {
		return ForgetPlayerReport{}, false, err
	}
	for _, p := range players {
		if p.DeviceID != playerID {
			continue
		}
		label := p.Alias
		if label == "" {
			label = p.Name
		}
		return ForgetPlayerReport{PlayerID: p.DeviceID, Name: label, Model: p.ProductType}, true, nil
	}
	return ForgetPlayerReport{}, false, nil
}

func fillForgetPlayerCounts(ctx context.Context, q *playersdb.Queries, playerID string, report *ForgetPlayerReport) error {
	h, err := q.PrivacyHistorySummaryForPlayer(ctx, playerID)
	if err != nil {
		return err
	}
	b, err := q.PrivacyBatterySummaryForPlayer(ctx, playerID)
	if err != nil {
		return err
	}
	report.HistoryCount, report.BatteryCount = h.Count, b.Count
	if report.BookmarkCount, err = q.CountPrivacyBookmarksForPlayer(ctx, playerID); err != nil {
		return err
	}
	if report.ListenerLinks, err = q.CountPrivacyListenerLinksForPlayer(ctx, playerID); err != nil {
		return err
	}
	if report.RoutineLinks, err = q.CountPrivacyRoutineLinksForPlayer(ctx, playerID); err != nil {
		return err
	}
	report.APIKeyLinks, err = q.CountPrivacyAPIKeyLinksForPlayer(ctx, playerID)
	return err
}

// ForgetPlayer removes one player and every associated record in one transaction, then vacuums.
func (r *Runtime) ForgetPlayer(ctx context.Context, playerID string) (ForgetPlayerReport, bool, error) {
	preview, found, err := r.PreviewForgetPlayer(ctx, playerID)
	if err != nil || !found {
		return preview, found, err
	}
	var removed int64
	err = runWriteTx(ctx, r.Players.tenant.write, func(tx *sql.Tx) error {
		var txErr error
		removed, txErr = forgetPlayerRowsTx(ctx, playersdb.New(tx), playerID)
		return txErr
	})
	if err != nil || removed == 0 {
		return preview, false, err
	}
	_, err = r.Players.tenant.write.ExecContext(ctx, mustSQL("sql/vacuum.sql"))
	return preview, true, err
}

func forgetPlayerRowsTx(ctx context.Context, q *playersdb.Queries, playerID string) (int64, error) {
	if _, err := deletePlayerHistoryTx(ctx, q, playerID); err != nil {
		return 0, err
	}
	if err := deletePlayerLinkedRowsTx(ctx, q, playerID); err != nil {
		return 0, err
	}
	removed, err := q.DeletePrivacyPlayer(ctx, playerID)
	if err != nil {
		return 0, err
	}
	return removed, q.BumpPrivacyPlayerCollection(ctx)
}

func deletePlayerLinkedRowsTx(ctx context.Context, q *playersdb.Queries, playerID string) error {
	if _, err := q.DeletePrivacyBatteryLogForPlayer(ctx, playerID); err != nil {
		return err
	}
	if _, err := q.DeletePrivacyBookmarksForPlayer(ctx, playerID); err != nil {
		return err
	}
	if _, err := q.DeletePrivacyListenerPlayersForPlayer(ctx, playerID); err != nil {
		return err
	}
	if _, err := q.DeletePrivacyRoutinePlayersForPlayer(ctx, playerID); err != nil {
		return err
	}
	if err := q.DeletePrivacyRoutineRunsForPlayer(ctx, playerID); err != nil {
		return err
	}
	if _, err := q.DeletePrivacyAPIKeyPlayersForPlayer(ctx, playerID); err != nil {
		return err
	}
	return q.DeletePrivacyCommandLogForPlayer(ctx, playerID)
}

func runWriteTx(ctx context.Context, db *sql.DB, fn func(*sql.Tx) error) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}
