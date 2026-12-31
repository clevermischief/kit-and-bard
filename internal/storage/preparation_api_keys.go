package storage

import (
	"context"

	"kitandbard/internal/storage/cutoverdb"
	"kitandbard/internal/storage/playersdb"
)

// playerKeyCopyTables copies API keys, their players and cards, and
// the command log.
// Keys come before the tables that point at them.
func playerKeyCopyTables(source *cutoverdb.Queries, target *playersdb.Queries) []preparedTable {
	return []preparedTable{
		{name: "api_keys", initial: `[-9223372036854775808]`, pageSize: 256, clear: target.ClearKeys, insert: target.ImportKeys,
			source: func(ctx context.Context, page copyCursor) ([]copyRecord, error) {
				rows, err := source.ReadKeys(ctx, cutoverdb.ReadKeysParams{AfterKey: page.key, FirstPage: page.first})
				return projectCopyPage(rows, err, func(row cutoverdb.ReadKeysRow) copyRecord { return copyRecord{row.Cursor, row.Record} })
			},
			target: func(ctx context.Context, page copyCursor) ([]copyRecord, error) {
				rows, err := target.ReadKeys(ctx, playersdb.ReadKeysParams{AfterKey: page.key, FirstPage: page.first})
				return projectCopyPage(rows, err, func(row playersdb.ReadKeysRow) copyRecord { return copyRecord{row.Cursor, row.Record} })
			},
		},
		{name: "api_key_players", initial: `[-9223372036854775808,""]`, pageSize: 256, clear: target.ClearKeyPlayerRows, insert: target.ImportKeyPlayerRows,
			source: func(ctx context.Context, page copyCursor) ([]copyRecord, error) {
				rows, err := source.ReadKeyPlayerRows(ctx, cutoverdb.ReadKeyPlayerRowsParams{AfterKey: page.key, FirstPage: page.first})
				return projectCopyPage(rows, err, func(row cutoverdb.ReadKeyPlayerRowsRow) copyRecord { return copyRecord{row.Cursor, row.Record} })
			},
			target: func(ctx context.Context, page copyCursor) ([]copyRecord, error) {
				rows, err := target.ReadKeyPlayerRows(ctx, playersdb.ReadKeyPlayerRowsParams{AfterKey: page.key, FirstPage: page.first})
				return projectCopyPage(rows, err, func(row playersdb.ReadKeyPlayerRowsRow) copyRecord { return copyRecord{row.Cursor, row.Record} })
			},
		},
		{name: "api_key_cards", initial: `[-9223372036854775808,""]`, pageSize: 256, clear: target.ClearKeyCardRows, insert: target.ImportKeyCardRows,
			source: func(ctx context.Context, page copyCursor) ([]copyRecord, error) {
				rows, err := source.ReadKeyCardRows(ctx, cutoverdb.ReadKeyCardRowsParams{AfterKey: page.key, FirstPage: page.first})
				return projectCopyPage(rows, err, func(row cutoverdb.ReadKeyCardRowsRow) copyRecord { return copyRecord{row.Cursor, row.Record} })
			},
			target: func(ctx context.Context, page copyCursor) ([]copyRecord, error) {
				rows, err := target.ReadKeyCardRows(ctx, playersdb.ReadKeyCardRowsParams{AfterKey: page.key, FirstPage: page.first})
				return projectCopyPage(rows, err, func(row playersdb.ReadKeyCardRowsRow) copyRecord { return copyRecord{row.Cursor, row.Record} })
			},
		},
		{name: "command_log", initial: `[-9223372036854775808]`, pageSize: 256, clear: target.ClearCommandLogRows, insert: target.ImportCommandLogRows,
			source: func(ctx context.Context, page copyCursor) ([]copyRecord, error) {
				rows, err := source.ReadCommandLogRows(ctx, cutoverdb.ReadCommandLogRowsParams{AfterKey: page.key, FirstPage: page.first})
				return projectCopyPage(rows, err, func(row cutoverdb.ReadCommandLogRowsRow) copyRecord { return copyRecord{row.Cursor, row.Record} })
			},
			target: func(ctx context.Context, page copyCursor) ([]copyRecord, error) {
				rows, err := target.ReadCommandLogRows(ctx, playersdb.ReadCommandLogRowsParams{AfterKey: page.key, FirstPage: page.first})
				return projectCopyPage(rows, err, func(row playersdb.ReadCommandLogRowsRow) copyRecord { return copyRecord{row.Cursor, row.Record} })
			},
		},
	}
}
