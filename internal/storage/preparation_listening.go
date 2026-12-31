package storage

import (
	"context"

	"kitandbard/internal/storage/cutoverdb"
	"kitandbard/internal/storage/playersdb"
)

// playerTotalsCopyTables copies daily listening totals and finished cards.
func playerTotalsCopyTables(source *cutoverdb.Queries, target *playersdb.Queries) []preparedTable {
	return []preparedTable{
		{name: "listening_days", initial: `["","",""]`, pageSize: 256, clear: target.ClearListeningDayRows, insert: target.ImportListeningDayRows,
			source: func(ctx context.Context, page copyCursor) ([]copyRecord, error) {
				rows, err := source.ReadListeningDayRows(ctx, cutoverdb.ReadListeningDayRowsParams{AfterKey: page.key, FirstPage: page.first})
				return projectCopyPage(rows, err, func(row cutoverdb.ReadListeningDayRowsRow) copyRecord { return copyRecord{row.Cursor, row.Record} })
			},
			target: func(ctx context.Context, page copyCursor) ([]copyRecord, error) {
				rows, err := target.ReadListeningDayRows(ctx, playersdb.ReadListeningDayRowsParams{AfterKey: page.key, FirstPage: page.first})
				return projectCopyPage(rows, err, func(row playersdb.ReadListeningDayRowsRow) copyRecord { return copyRecord{row.Cursor, row.Record} })
			},
		},
		{name: "listening_finishes", initial: `["","",-9223372036854775808]`, pageSize: 256, clear: target.ClearListeningFinishRows, insert: target.ImportListeningFinishRows,
			source: func(ctx context.Context, page copyCursor) ([]copyRecord, error) {
				rows, err := source.ReadListeningFinishRows(ctx, cutoverdb.ReadListeningFinishRowsParams{AfterKey: page.key, FirstPage: page.first})
				return projectCopyPage(rows, err, func(row cutoverdb.ReadListeningFinishRowsRow) copyRecord { return copyRecord{row.Cursor, row.Record} })
			},
			target: func(ctx context.Context, page copyCursor) ([]copyRecord, error) {
				rows, err := target.ReadListeningFinishRows(ctx, playersdb.ReadListeningFinishRowsParams{AfterKey: page.key, FirstPage: page.first})
				return projectCopyPage(rows, err, func(row playersdb.ReadListeningFinishRowsRow) copyRecord { return copyRecord{row.Cursor, row.Record} })
			},
		},
	}
}
