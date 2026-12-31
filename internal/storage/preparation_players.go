package storage

import (
	"context"
	"kitandbard/internal/storage/cutoverdb"
	"kitandbard/internal/storage/playersdb"
)

func playersCopyTables(source *cutoverdb.Queries, target *playersdb.Queries) []preparedTable {
	tables := append(playerConfigCopyTables(source, target), playerListeningCopyTables(source, target)...)
	tables = append(tables, playerObservationCopyTables(source, target)...)
	tables = append(tables, playerAutomationCopyTables(source, target)...)
	tables = append(tables, playerListenerCopyTables(source, target)...)
	tables = append(tables, playerKeyCopyTables(source, target)...)
	return append(tables, playerTotalsCopyTables(source, target)...)
}

// playerAutomationCopyTables copies alert channels and routines with their runs.
// Routines come before the tables that point at them.
func playerAutomationCopyTables(source *cutoverdb.Queries, target *playersdb.Queries) []preparedTable {
	return []preparedTable{
		{name: "notify_channels", initial: `[-9223372036854775808]`, pageSize: 256, clear: target.ClearNotifyChannels, insert: target.ImportNotifyChannels,
			source: func(ctx context.Context, page copyCursor) ([]copyRecord, error) {
				rows, err := source.ReadNotifyChannels(ctx, cutoverdb.ReadNotifyChannelsParams{AfterKey: page.key, FirstPage: page.first})
				return projectCopyPage(rows, err, func(row cutoverdb.ReadNotifyChannelsRow) copyRecord { return copyRecord{row.Cursor, row.Record} })
			},
			target: func(ctx context.Context, page copyCursor) ([]copyRecord, error) {
				rows, err := target.ReadNotifyChannels(ctx, playersdb.ReadNotifyChannelsParams{AfterKey: page.key, FirstPage: page.first})
				return projectCopyPage(rows, err, func(row playersdb.ReadNotifyChannelsRow) copyRecord { return copyRecord{row.Cursor, row.Record} })
			},
		},
		{name: "routines", initial: `[-9223372036854775808]`, pageSize: 256, clear: target.ClearRoutines, insert: target.ImportRoutines,
			source: func(ctx context.Context, page copyCursor) ([]copyRecord, error) {
				rows, err := source.ReadRoutines(ctx, cutoverdb.ReadRoutinesParams{AfterKey: page.key, FirstPage: page.first})
				return projectCopyPage(rows, err, func(row cutoverdb.ReadRoutinesRow) copyRecord { return copyRecord{row.Cursor, row.Record} })
			},
			target: func(ctx context.Context, page copyCursor) ([]copyRecord, error) {
				rows, err := target.ReadRoutines(ctx, playersdb.ReadRoutinesParams{AfterKey: page.key, FirstPage: page.first})
				return projectCopyPage(rows, err, func(row playersdb.ReadRoutinesRow) copyRecord { return copyRecord{row.Cursor, row.Record} })
			},
		},
		{name: "routine_players", initial: `[-9223372036854775808,""]`, pageSize: 256, clear: target.ClearRoutinePlayers, insert: target.ImportRoutinePlayers,
			source: func(ctx context.Context, page copyCursor) ([]copyRecord, error) {
				rows, err := source.ReadRoutinePlayers(ctx, cutoverdb.ReadRoutinePlayersParams{AfterKey: page.key, FirstPage: page.first})
				return projectCopyPage(rows, err, func(row cutoverdb.ReadRoutinePlayersRow) copyRecord { return copyRecord{row.Cursor, row.Record} })
			},
			target: func(ctx context.Context, page copyCursor) ([]copyRecord, error) {
				rows, err := target.ReadRoutinePlayers(ctx, playersdb.ReadRoutinePlayersParams{AfterKey: page.key, FirstPage: page.first})
				return projectCopyPage(rows, err, func(row playersdb.ReadRoutinePlayersRow) copyRecord { return copyRecord{row.Cursor, row.Record} })
			},
		},
		{name: "routine_runs", initial: `[-9223372036854775808]`, pageSize: 256, clear: target.ClearRoutineRuns, insert: target.ImportRoutineRuns,
			source: func(ctx context.Context, page copyCursor) ([]copyRecord, error) {
				rows, err := source.ReadRoutineRuns(ctx, cutoverdb.ReadRoutineRunsParams{AfterKey: page.key, FirstPage: page.first})
				return projectCopyPage(rows, err, func(row cutoverdb.ReadRoutineRunsRow) copyRecord { return copyRecord{row.Cursor, row.Record} })
			},
			target: func(ctx context.Context, page copyCursor) ([]copyRecord, error) {
				rows, err := target.ReadRoutineRuns(ctx, playersdb.ReadRoutineRunsParams{AfterKey: page.key, FirstPage: page.first})
				return projectCopyPage(rows, err, func(row playersdb.ReadRoutineRunsRow) copyRecord { return copyRecord{row.Cursor, row.Record} })
			},
		},
	}
}

func playerConfigCopyTables(source *cutoverdb.Queries, target *playersdb.Queries) []preparedTable {
	return []preparedTable{
		{name: "settings", initial: `["",""]`, pageSize: 256, clear: target.ClearSettings, insert: target.ImportSettings,
			source: func(ctx context.Context, page copyCursor) ([]copyRecord, error) {
				rows, err := source.ReadSettings(ctx, cutoverdb.ReadSettingsParams{AfterKey: page.key, FirstPage: page.first})
				return projectCopyPage(rows, err, func(row cutoverdb.ReadSettingsRow) copyRecord { return copyRecord{row.Cursor, row.Record} })
			},
			target: func(ctx context.Context, page copyCursor) ([]copyRecord, error) {
				rows, err := target.ReadSettings(ctx, playersdb.ReadSettingsParams{AfterKey: page.key, FirstPage: page.first})
				return projectCopyPage(rows, err, func(row playersdb.ReadSettingsRow) copyRecord { return copyRecord{row.Cursor, row.Record} })
			},
		},
		{name: "player_collection", initial: `[-9223372036854775808]`, pageSize: 256, clear: target.ClearPlayerCollection, insert: target.ImportPlayerCollection,
			source: func(ctx context.Context, page copyCursor) ([]copyRecord, error) {
				rows, err := source.ReadPlayerCollection(ctx, cutoverdb.ReadPlayerCollectionParams{AfterKey: page.key, FirstPage: page.first})
				return projectCopyPage(rows, err, func(row cutoverdb.ReadPlayerCollectionRow) copyRecord { return copyRecord{row.Cursor, row.Record} })
			},
			target: func(ctx context.Context, page copyCursor) ([]copyRecord, error) {
				rows, err := target.ReadPlayerCollection(ctx, playersdb.ReadPlayerCollectionParams{AfterKey: page.key, FirstPage: page.first})
				return projectCopyPage(rows, err, func(row playersdb.ReadPlayerCollectionRow) copyRecord { return copyRecord{row.Cursor, row.Record} })
			},
		},
		{name: "players", initial: `[""]`, pageSize: 256, clear: target.ClearPlayers, insert: target.ImportPlayers,
			source: func(ctx context.Context, page copyCursor) ([]copyRecord, error) {
				rows, err := source.ReadPlayers(ctx, cutoverdb.ReadPlayersParams{AfterKey: page.key, FirstPage: page.first})
				return projectCopyPage(rows, err, func(row cutoverdb.ReadPlayersRow) copyRecord { return copyRecord{row.Cursor, row.Record} })
			},
			target: func(ctx context.Context, page copyCursor) ([]copyRecord, error) {
				rows, err := target.ReadPlayers(ctx, playersdb.ReadPlayersParams{AfterKey: page.key, FirstPage: page.first})
				return projectCopyPage(rows, err, func(row playersdb.ReadPlayersRow) copyRecord { return copyRecord{row.Cursor, row.Record} })
			},
		},
		{name: "card_titles", initial: `[""]`, pageSize: 256, clear: target.ClearCardTitles, insert: target.ImportCardTitles,
			source: func(ctx context.Context, page copyCursor) ([]copyRecord, error) {
				rows, err := source.ReadCardTitles(ctx, cutoverdb.ReadCardTitlesParams{AfterKey: page.key, FirstPage: page.first})
				return projectCopyPage(rows, err, func(row cutoverdb.ReadCardTitlesRow) copyRecord { return copyRecord{row.Cursor, row.Record} })
			},
			target: func(ctx context.Context, page copyCursor) ([]copyRecord, error) {
				rows, err := target.ReadCardTitles(ctx, playersdb.ReadCardTitlesParams{AfterKey: page.key, FirstPage: page.first})
				return projectCopyPage(rows, err, func(row playersdb.ReadCardTitlesRow) copyRecord { return copyRecord{row.Cursor, row.Record} })
			},
		},
	}
}

func playerListeningCopyTables(source *cutoverdb.Queries, target *playersdb.Queries) []preparedTable {
	return []preparedTable{
		{name: "listening_history", initial: `[""]`, pageSize: 256, clear: target.ClearListeningHistory, insert: target.ImportListeningHistory,
			source: func(ctx context.Context, page copyCursor) ([]copyRecord, error) {
				rows, err := source.ReadListeningHistory(ctx, cutoverdb.ReadListeningHistoryParams{AfterKey: page.key, FirstPage: page.first})
				return projectCopyPage(rows, err, func(row cutoverdb.ReadListeningHistoryRow) copyRecord { return copyRecord{row.Cursor, row.Record} })
			},
			target: func(ctx context.Context, page copyCursor) ([]copyRecord, error) {
				rows, err := target.ReadListeningHistory(ctx, playersdb.ReadListeningHistoryParams{AfterKey: page.key, FirstPage: page.first})
				return projectCopyPage(rows, err, func(row playersdb.ReadListeningHistoryRow) copyRecord { return copyRecord{row.Cursor, row.Record} })
			},
		},
		{name: "history_play_sends", initial: `[""]`, pageSize: 256, clear: target.ClearHistoryPlaySends, insert: target.ImportHistoryPlaySends,
			source: func(ctx context.Context, page copyCursor) ([]copyRecord, error) {
				rows, err := source.ReadHistoryPlaySends(ctx, cutoverdb.ReadHistoryPlaySendsParams{AfterKey: page.key, FirstPage: page.first})
				return projectCopyPage(rows, err, func(row cutoverdb.ReadHistoryPlaySendsRow) copyRecord { return copyRecord{row.Cursor, row.Record} })
			},
			target: func(ctx context.Context, page copyCursor) ([]copyRecord, error) {
				rows, err := target.ReadHistoryPlaySends(ctx, playersdb.ReadHistoryPlaySendsParams{AfterKey: page.key, FirstPage: page.first})
				return projectCopyPage(rows, err, func(row playersdb.ReadHistoryPlaySendsRow) copyRecord { return copyRecord{row.Cursor, row.Record} })
			},
		},
		{name: "bookmark_settings", initial: `[""]`, pageSize: 256, clear: target.ClearBookmarkSettings, insert: target.ImportBookmarkSettings,
			source: func(ctx context.Context, page copyCursor) ([]copyRecord, error) {
				rows, err := source.ReadBookmarkSettings(ctx, cutoverdb.ReadBookmarkSettingsParams{AfterKey: page.key, FirstPage: page.first})
				return projectCopyPage(rows, err, func(row cutoverdb.ReadBookmarkSettingsRow) copyRecord { return copyRecord{row.Cursor, row.Record} })
			},
			target: func(ctx context.Context, page copyCursor) ([]copyRecord, error) {
				rows, err := target.ReadBookmarkSettings(ctx, playersdb.ReadBookmarkSettingsParams{AfterKey: page.key, FirstPage: page.first})
				return projectCopyPage(rows, err, func(row playersdb.ReadBookmarkSettingsRow) copyRecord { return copyRecord{row.Cursor, row.Record} })
			},
		},
		{name: "bookmark_points", initial: `[""]`, pageSize: 256, clear: target.ClearBookmarkPoints, insert: target.ImportBookmarkPoints,
			source: func(ctx context.Context, page copyCursor) ([]copyRecord, error) {
				rows, err := source.ReadBookmarkPoints(ctx, cutoverdb.ReadBookmarkPointsParams{AfterKey: page.key, FirstPage: page.first})
				return projectCopyPage(rows, err, func(row cutoverdb.ReadBookmarkPointsRow) copyRecord { return copyRecord{row.Cursor, row.Record} })
			},
			target: func(ctx context.Context, page copyCursor) ([]copyRecord, error) {
				rows, err := target.ReadBookmarkPoints(ctx, playersdb.ReadBookmarkPointsParams{AfterKey: page.key, FirstPage: page.first})
				return projectCopyPage(rows, err, func(row playersdb.ReadBookmarkPointsRow) copyRecord { return copyRecord{row.Cursor, row.Record} })
			},
		},
	}
}

func playerObservationCopyTables(source *cutoverdb.Queries, target *playersdb.Queries) []preparedTable {
	return []preparedTable{
		{name: "battery_settings", initial: `[-9223372036854775808]`, pageSize: 256, clear: target.ClearBatterySettings, insert: target.ImportBatterySettings,
			source: func(ctx context.Context, page copyCursor) ([]copyRecord, error) {
				rows, err := source.ReadBatterySettings(ctx, cutoverdb.ReadBatterySettingsParams{AfterKey: page.key, FirstPage: page.first})
				return projectCopyPage(rows, err, func(row cutoverdb.ReadBatterySettingsRow) copyRecord { return copyRecord{row.Cursor, row.Record} })
			},
			target: func(ctx context.Context, page copyCursor) ([]copyRecord, error) {
				rows, err := target.ReadBatterySettings(ctx, playersdb.ReadBatterySettingsParams{AfterKey: page.key, FirstPage: page.first})
				return projectCopyPage(rows, err, func(row playersdb.ReadBatterySettingsRow) copyRecord { return copyRecord{row.Cursor, row.Record} })
			},
		},
		{name: "battery_log", initial: `["","",-9223372036854775808]`, pageSize: 256, clear: target.ClearBatteryLog, insert: target.ImportBatteryLog,
			source: func(ctx context.Context, page copyCursor) ([]copyRecord, error) {
				rows, err := source.ReadBatteryLog(ctx, cutoverdb.ReadBatteryLogParams{AfterKey: page.key, FirstPage: page.first})
				return projectCopyPage(rows, err, func(row cutoverdb.ReadBatteryLogRow) copyRecord { return copyRecord{row.Cursor, row.Record} })
			},
			target: func(ctx context.Context, page copyCursor) ([]copyRecord, error) {
				rows, err := target.ReadBatteryLog(ctx, playersdb.ReadBatteryLogParams{AfterKey: page.key, FirstPage: page.first})
				return projectCopyPage(rows, err, func(row playersdb.ReadBatteryLogRow) copyRecord { return copyRecord{row.Cursor, row.Record} })
			},
		},
		{name: "battery_context", initial: `["","",-9223372036854775808]`, pageSize: 256, clear: target.ClearBatteryContext, insert: target.ImportBatteryContext,
			source: func(ctx context.Context, page copyCursor) ([]copyRecord, error) {
				rows, err := source.ReadBatteryContext(ctx, cutoverdb.ReadBatteryContextParams{AfterKey: page.key, FirstPage: page.first})
				return projectCopyPage(rows, err, func(row cutoverdb.ReadBatteryContextRow) copyRecord { return copyRecord{row.Cursor, row.Record} })
			},
			target: func(ctx context.Context, page copyCursor) ([]copyRecord, error) {
				rows, err := target.ReadBatteryContext(ctx, playersdb.ReadBatteryContextParams{AfterKey: page.key, FirstPage: page.first})
				return projectCopyPage(rows, err, func(row playersdb.ReadBatteryContextRow) copyRecord { return copyRecord{row.Cursor, row.Record} })
			},
		},
		{name: "card_usage", initial: `[""]`, pageSize: 256, clear: target.ClearCardUsage, insert: target.ImportCardUsage,
			source: func(ctx context.Context, page copyCursor) ([]copyRecord, error) {
				rows, err := source.ReadCardUsage(ctx, cutoverdb.ReadCardUsageParams{AfterKey: page.key, FirstPage: page.first})
				return projectCopyPage(rows, err, func(row cutoverdb.ReadCardUsageRow) copyRecord { return copyRecord{row.Cursor, row.Record} })
			},
			target: func(ctx context.Context, page copyCursor) ([]copyRecord, error) {
				rows, err := target.ReadCardUsage(ctx, playersdb.ReadCardUsageParams{AfterKey: page.key, FirstPage: page.first})
				return projectCopyPage(rows, err, func(row playersdb.ReadCardUsageRow) copyRecord { return copyRecord{row.Cursor, row.Record} })
			},
		},
	}
}
