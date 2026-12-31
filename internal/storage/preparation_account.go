package storage

import (
	"context"
	"kitandbard/internal/storage/accountdb"
	"kitandbard/internal/storage/cutoverdb"
)

func accountCopyTables(source *cutoverdb.Queries, target *accountdb.Queries) []preparedTable {
	return []preparedTable{
		{name: "yoto_accounts", initial: `[-9223372036854775808]`, pageSize: 256, clear: target.ClearYotoAccounts, insert: target.ImportYotoAccounts,
			source: func(ctx context.Context, page copyCursor) ([]copyRecord, error) {
				rows, err := source.ReadYotoAccounts(ctx, cutoverdb.ReadYotoAccountsParams{AfterKey: page.key, FirstPage: page.first})
				return projectCopyPage(rows, err, func(row cutoverdb.ReadYotoAccountsRow) copyRecord { return copyRecord{row.Cursor, row.Record} })
			},
			target: func(ctx context.Context, page copyCursor) ([]copyRecord, error) {
				rows, err := target.ReadYotoAccounts(ctx, accountdb.ReadYotoAccountsParams{AfterKey: page.key, FirstPage: page.first})
				return projectCopyPage(rows, err, func(row accountdb.ReadYotoAccountsRow) copyRecord { return copyRecord{row.Cursor, row.Record} })
			},
		},
	}
}
