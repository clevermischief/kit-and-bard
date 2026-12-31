package storage

import (
	"context"
	"kitandbard/internal/storage/cutoverdb"
	"kitandbard/internal/storage/librarydb"
)

func photoCopyTable(source *cutoverdb.Queries, target *librarydb.Queries) preparedTable {
	return preparedTable{name: "card_photos", initial: `[""]`, pageSize: 4, clear: target.ClearCardPhotos, insert: target.ImportCardPhotos,
		source: func(ctx context.Context, page copyCursor) ([]copyRecord, error) {
			rows, err := source.ReadCardPhotos(ctx, cutoverdb.ReadCardPhotosParams{AfterKey: page.key, FirstPage: page.first})
			return projectCopyPage(rows, err, func(row cutoverdb.ReadCardPhotosRow) copyRecord { return copyRecord{row.Cursor, row.Record} })
		},
		target: func(ctx context.Context, page copyCursor) ([]copyRecord, error) {
			rows, err := target.ReadCardPhotos(ctx, librarydb.ReadCardPhotosParams{AfterKey: page.key, FirstPage: page.first})
			return projectCopyPage(rows, err, func(row librarydb.ReadCardPhotosRow) copyRecord { return copyRecord{row.Cursor, row.Record} })
		},
	}
}

func libraryCopyTables(source *cutoverdb.Queries, target *librarydb.Queries) []preparedTable {
	return []preparedTable{
		{name: "library_cards", initial: `[""]`, pageSize: 256, clear: target.ClearLibraryCards, insert: target.ImportLibraryCards,
			source: func(ctx context.Context, page copyCursor) ([]copyRecord, error) {
				rows, err := source.ReadLibraryCards(ctx, cutoverdb.ReadLibraryCardsParams{AfterKey: page.key, FirstPage: page.first})
				return projectCopyPage(rows, err, func(row cutoverdb.ReadLibraryCardsRow) copyRecord { return copyRecord{row.Cursor, row.Record} })
			},
			target: func(ctx context.Context, page copyCursor) ([]copyRecord, error) {
				rows, err := target.ReadLibraryCards(ctx, librarydb.ReadLibraryCardsParams{AfterKey: page.key, FirstPage: page.first})
				return projectCopyPage(rows, err, func(row librarydb.ReadLibraryCardsRow) copyRecord { return copyRecord{row.Cursor, row.Record} })
			},
		},
		photoCopyTable(source, target),
		{name: "library_state", initial: `[-9223372036854775808]`, pageSize: 256, clear: target.ClearLibraryState, insert: target.ImportLibraryState,
			source: func(ctx context.Context, page copyCursor) ([]copyRecord, error) {
				rows, err := source.ReadLibraryState(ctx, cutoverdb.ReadLibraryStateParams{AfterKey: page.key, FirstPage: page.first})
				return projectCopyPage(rows, err, func(row cutoverdb.ReadLibraryStateRow) copyRecord { return copyRecord{row.Cursor, row.Record} })
			},
			target: func(ctx context.Context, page copyCursor) ([]copyRecord, error) {
				rows, err := target.ReadLibraryState(ctx, librarydb.ReadLibraryStateParams{AfterKey: page.key, FirstPage: page.first})
				return projectCopyPage(rows, err, func(row librarydb.ReadLibraryStateRow) copyRecord { return copyRecord{row.Cursor, row.Record} })
			},
		},
		{name: "card_details", initial: `[""]`, pageSize: 1, clear: target.ClearCardDetails, insert: target.ImportCardDetails,
			source: func(ctx context.Context, page copyCursor) ([]copyRecord, error) {
				rows, err := source.ReadCardDetails(ctx, cutoverdb.ReadCardDetailsParams{AfterKey: page.key, FirstPage: page.first})
				return projectCopyPage(rows, err, func(row cutoverdb.ReadCardDetailsRow) copyRecord { return copyRecord{row.Cursor, row.Record} })
			},
			target: func(ctx context.Context, page copyCursor) ([]copyRecord, error) {
				rows, err := target.ReadCardDetails(ctx, librarydb.ReadCardDetailsParams{AfterKey: page.key, FirstPage: page.first})
				return projectCopyPage(rows, err, func(row librarydb.ReadCardDetailsRow) copyRecord { return copyRecord{row.Cursor, row.Record} })
			},
		},
		{name: "card_annotations", initial: `[""]`, pageSize: 256, clear: target.ClearCardAnnotations, insert: target.ImportCardAnnotations,
			source: func(ctx context.Context, page copyCursor) ([]copyRecord, error) {
				rows, err := source.ReadCardAnnotations(ctx, cutoverdb.ReadCardAnnotationsParams{AfterKey: page.key, FirstPage: page.first})
				return projectCopyPage(rows, err, func(row cutoverdb.ReadCardAnnotationsRow) copyRecord { return copyRecord{row.Cursor, row.Record} })
			},
			target: func(ctx context.Context, page copyCursor) ([]copyRecord, error) {
				rows, err := target.ReadCardAnnotations(ctx, librarydb.ReadCardAnnotationsParams{AfterKey: page.key, FirstPage: page.first})
				return projectCopyPage(rows, err, func(row librarydb.ReadCardAnnotationsRow) copyRecord { return copyRecord{row.Cursor, row.Record} })
			},
		},
		{name: "card_relationship_state", initial: `[-9223372036854775808]`, pageSize: 256, clear: target.ClearCardRelationshipState, insert: target.ImportCardRelationshipState,
			source: func(ctx context.Context, page copyCursor) ([]copyRecord, error) {
				rows, err := source.ReadCardRelationshipState(ctx, cutoverdb.ReadCardRelationshipStateParams{AfterKey: page.key, FirstPage: page.first})
				return projectCopyPage(rows, err, func(row cutoverdb.ReadCardRelationshipStateRow) copyRecord { return copyRecord{row.Cursor, row.Record} })
			},
			target: func(ctx context.Context, page copyCursor) ([]copyRecord, error) {
				rows, err := target.ReadCardRelationshipState(ctx, librarydb.ReadCardRelationshipStateParams{AfterKey: page.key, FirstPage: page.first})
				return projectCopyPage(rows, err, func(row librarydb.ReadCardRelationshipStateRow) copyRecord { return copyRecord{row.Cursor, row.Record} })
			},
		},
		{name: "card_version_members", initial: `[""]`, pageSize: 256, clear: target.ClearCardVersionMembers, insert: target.ImportCardVersionMembers,
			source: func(ctx context.Context, page copyCursor) ([]copyRecord, error) {
				rows, err := source.ReadCardVersionMembers(ctx, cutoverdb.ReadCardVersionMembersParams{AfterKey: page.key, FirstPage: page.first})
				return projectCopyPage(rows, err, func(row cutoverdb.ReadCardVersionMembersRow) copyRecord { return copyRecord{row.Cursor, row.Record} })
			},
			target: func(ctx context.Context, page copyCursor) ([]copyRecord, error) {
				rows, err := target.ReadCardVersionMembers(ctx, librarydb.ReadCardVersionMembersParams{AfterKey: page.key, FirstPage: page.first})
				return projectCopyPage(rows, err, func(row librarydb.ReadCardVersionMembersRow) copyRecord { return copyRecord{row.Cursor, row.Record} })
			},
		},
		{name: "card_series_settings", initial: `[""]`, pageSize: 256, clear: target.ClearCardSeriesSettings, insert: target.ImportCardSeriesSettings,
			source: func(ctx context.Context, page copyCursor) ([]copyRecord, error) {
				rows, err := source.ReadCardSeriesSettings(ctx, cutoverdb.ReadCardSeriesSettingsParams{AfterKey: page.key, FirstPage: page.first})
				return projectCopyPage(rows, err, func(row cutoverdb.ReadCardSeriesSettingsRow) copyRecord { return copyRecord{row.Cursor, row.Record} })
			},
			target: func(ctx context.Context, page copyCursor) ([]copyRecord, error) {
				rows, err := target.ReadCardSeriesSettings(ctx, librarydb.ReadCardSeriesSettingsParams{AfterKey: page.key, FirstPage: page.first})
				return projectCopyPage(rows, err, func(row librarydb.ReadCardSeriesSettingsRow) copyRecord { return copyRecord{row.Cursor, row.Record} })
			},
		},
	}
}
