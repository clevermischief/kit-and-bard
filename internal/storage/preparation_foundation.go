package storage

import (
	"context"
	"kitandbard/internal/storage/cutoverdb"
	"kitandbard/internal/storage/foundationdb"
)

func foundationCopyTables(source *cutoverdb.Queries, target *foundationdb.Queries) []preparedTable {
	return []preparedTable{
		{name: "users", initial: `[-9223372036854775808]`, pageSize: 256, clear: target.ClearUsers, insert: target.ImportUsers,
			source: func(ctx context.Context, page copyCursor) ([]copyRecord, error) {
				rows, err := source.ReadUsers(ctx, cutoverdb.ReadUsersParams{AfterKey: page.key, FirstPage: page.first})
				return projectCopyPage(rows, err, func(row cutoverdb.ReadUsersRow) copyRecord { return copyRecord{row.Cursor, row.Record} })
			},
			target: func(ctx context.Context, page copyCursor) ([]copyRecord, error) {
				rows, err := target.ReadUsers(ctx, foundationdb.ReadUsersParams{AfterKey: page.key, FirstPage: page.first})
				return projectCopyPage(rows, err, func(row foundationdb.ReadUsersRow) copyRecord { return copyRecord{row.Cursor, row.Record} })
			},
		},
		{name: "sessions", initial: `[""]`, pageSize: 256, clear: target.ClearSessions, insert: target.ImportSessions,
			source: func(ctx context.Context, page copyCursor) ([]copyRecord, error) {
				rows, err := source.ReadSessions(ctx, cutoverdb.ReadSessionsParams{AfterKey: page.key, FirstPage: page.first})
				return projectCopyPage(rows, err, func(row cutoverdb.ReadSessionsRow) copyRecord { return copyRecord{row.Cursor, row.Record} })
			},
			target: func(ctx context.Context, page copyCursor) ([]copyRecord, error) {
				rows, err := target.ReadSessions(ctx, foundationdb.ReadSessionsParams{AfterKey: page.key, FirstPage: page.first})
				return projectCopyPage(rows, err, func(row foundationdb.ReadSessionsRow) copyRecord { return copyRecord{row.Cursor, row.Record} })
			},
		},
		{name: "checkin_settings", initial: `[-9223372036854775808]`, pageSize: 256, clear: target.ClearCheckinSettings, insert: target.ImportCheckinSettings,
			source: func(ctx context.Context, page copyCursor) ([]copyRecord, error) {
				rows, err := source.ReadCheckinSettings(ctx, cutoverdb.ReadCheckinSettingsParams{AfterKey: page.key, FirstPage: page.first})
				return projectCopyPage(rows, err, func(row cutoverdb.ReadCheckinSettingsRow) copyRecord { return copyRecord{row.Cursor, row.Record} })
			},
			target: func(ctx context.Context, page copyCursor) ([]copyRecord, error) {
				rows, err := target.ReadCheckinSettings(ctx, foundationdb.ReadCheckinSettingsParams{AfterKey: page.key, FirstPage: page.first})
				return projectCopyPage(rows, err, func(row foundationdb.ReadCheckinSettingsRow) copyRecord { return copyRecord{row.Cursor, row.Record} })
			},
		},
		{name: "oauth_settings", initial: `[-9223372036854775808]`, pageSize: 256, clear: target.ClearOAuthSettings, insert: target.ImportOAuthSettings,
			source: func(ctx context.Context, page copyCursor) ([]copyRecord, error) {
				rows, err := source.ReadOAuthSettings(ctx, cutoverdb.ReadOAuthSettingsParams{AfterKey: page.key, FirstPage: page.first})
				return projectCopyPage(rows, err, func(row cutoverdb.ReadOAuthSettingsRow) copyRecord { return copyRecord{row.Cursor, row.Record} })
			},
			target: func(ctx context.Context, page copyCursor) ([]copyRecord, error) {
				rows, err := target.ReadOAuthSettings(ctx, foundationdb.ReadOAuthSettingsParams{AfterKey: page.key, FirstPage: page.first})
				return projectCopyPage(rows, err, func(row foundationdb.ReadOAuthSettingsRow) copyRecord { return copyRecord{row.Cursor, row.Record} })
			},
		},
	}
}
