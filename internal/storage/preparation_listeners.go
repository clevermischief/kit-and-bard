package storage

import (
	"context"

	"kitandbard/internal/storage/cutoverdb"
	"kitandbard/internal/storage/playersdb"
)

// playerListenerCopyTables copies listener profiles, their players and favourites, and card
// ratings, then who listened to history entries. Profiles come before the
// tables that point at them.
func playerListenerCopyTables(source *cutoverdb.Queries, target *playersdb.Queries) []preparedTable {
	return []preparedTable{
		{name: "listener_profiles", initial: `[-9223372036854775808]`, pageSize: 256, clear: target.ClearListenerProfiles, insert: target.ImportListenerProfiles,
			source: func(ctx context.Context, page copyCursor) ([]copyRecord, error) {
				rows, err := source.ReadListenerProfiles(ctx, cutoverdb.ReadListenerProfilesParams{AfterKey: page.key, FirstPage: page.first})
				return projectCopyPage(rows, err, func(row cutoverdb.ReadListenerProfilesRow) copyRecord { return copyRecord{row.Cursor, row.Record} })
			},
			target: func(ctx context.Context, page copyCursor) ([]copyRecord, error) {
				rows, err := target.ReadListenerProfiles(ctx, playersdb.ReadListenerProfilesParams{AfterKey: page.key, FirstPage: page.first})
				return projectCopyPage(rows, err, func(row playersdb.ReadListenerProfilesRow) copyRecord { return copyRecord{row.Cursor, row.Record} })
			},
		},
		{name: "listener_players", initial: `[-9223372036854775808,""]`, pageSize: 256, clear: target.ClearListenerPlayers, insert: target.ImportListenerPlayers,
			source: func(ctx context.Context, page copyCursor) ([]copyRecord, error) {
				rows, err := source.ReadListenerPlayers(ctx, cutoverdb.ReadListenerPlayersParams{AfterKey: page.key, FirstPage: page.first})
				return projectCopyPage(rows, err, func(row cutoverdb.ReadListenerPlayersRow) copyRecord { return copyRecord{row.Cursor, row.Record} })
			},
			target: func(ctx context.Context, page copyCursor) ([]copyRecord, error) {
				rows, err := target.ReadListenerPlayers(ctx, playersdb.ReadListenerPlayersParams{AfterKey: page.key, FirstPage: page.first})
				return projectCopyPage(rows, err, func(row playersdb.ReadListenerPlayersRow) copyRecord { return copyRecord{row.Cursor, row.Record} })
			},
		},
		{name: "listener_favourites", initial: `[-9223372036854775808,""]`, pageSize: 256, clear: target.ClearListenerFavourites, insert: target.ImportListenerFavourites,
			source: func(ctx context.Context, page copyCursor) ([]copyRecord, error) {
				rows, err := source.ReadListenerFavourites(ctx, cutoverdb.ReadListenerFavouritesParams{AfterKey: page.key, FirstPage: page.first})
				return projectCopyPage(rows, err, func(row cutoverdb.ReadListenerFavouritesRow) copyRecord { return copyRecord{row.Cursor, row.Record} })
			},
			target: func(ctx context.Context, page copyCursor) ([]copyRecord, error) {
				rows, err := target.ReadListenerFavourites(ctx, playersdb.ReadListenerFavouritesParams{AfterKey: page.key, FirstPage: page.first})
				return projectCopyPage(rows, err, func(row playersdb.ReadListenerFavouritesRow) copyRecord { return copyRecord{row.Cursor, row.Record} })
			},
		},
		{name: "card_ratings", initial: `[""]`, pageSize: 256, clear: target.ClearCardRatings, insert: target.ImportCardRatings,
			source: func(ctx context.Context, page copyCursor) ([]copyRecord, error) {
				rows, err := source.ReadCardRatings(ctx, cutoverdb.ReadCardRatingsParams{AfterKey: page.key, FirstPage: page.first})
				return projectCopyPage(rows, err, func(row cutoverdb.ReadCardRatingsRow) copyRecord { return copyRecord{row.Cursor, row.Record} })
			},
			target: func(ctx context.Context, page copyCursor) ([]copyRecord, error) {
				rows, err := target.ReadCardRatings(ctx, playersdb.ReadCardRatingsParams{AfterKey: page.key, FirstPage: page.first})
				return projectCopyPage(rows, err, func(row playersdb.ReadCardRatingsRow) copyRecord { return copyRecord{row.Cursor, row.Record} })
			},
		},
		{name: "history_listeners", initial: `[""]`, pageSize: 256, clear: target.ClearHistoryListenerRows, insert: target.ImportHistoryListeners,
			source: func(ctx context.Context, page copyCursor) ([]copyRecord, error) {
				rows, err := source.ReadHistoryListeners(ctx, cutoverdb.ReadHistoryListenersParams{AfterKey: page.key, FirstPage: page.first})
				return projectCopyPage(rows, err, func(row cutoverdb.ReadHistoryListenersRow) copyRecord { return copyRecord{row.Cursor, row.Record} })
			},
			target: func(ctx context.Context, page copyCursor) ([]copyRecord, error) {
				rows, err := target.ReadHistoryListeners(ctx, playersdb.ReadHistoryListenersParams{AfterKey: page.key, FirstPage: page.first})
				return projectCopyPage(rows, err, func(row playersdb.ReadHistoryListenersRow) copyRecord { return copyRecord{row.Cursor, row.Record} })
			},
		},
		{name: "history_listener_links", initial: `["",-9223372036854775808]`, pageSize: 256, clear: target.ClearHistoryListenerLinks, insert: target.ImportHistoryListenerLinks,
			source: func(ctx context.Context, page copyCursor) ([]copyRecord, error) {
				rows, err := source.ReadHistoryListenerLinks(ctx, cutoverdb.ReadHistoryListenerLinksParams{AfterKey: page.key, FirstPage: page.first})
				return projectCopyPage(rows, err, func(row cutoverdb.ReadHistoryListenerLinksRow) copyRecord { return copyRecord{row.Cursor, row.Record} })
			},
			target: func(ctx context.Context, page copyCursor) ([]copyRecord, error) {
				rows, err := target.ReadHistoryListenerLinks(ctx, playersdb.ReadHistoryListenerLinksParams{AfterKey: page.key, FirstPage: page.first})
				return projectCopyPage(rows, err, func(row playersdb.ReadHistoryListenerLinksRow) copyRecord { return copyRecord{row.Cursor, row.Record} })
			},
		},
	}
}
