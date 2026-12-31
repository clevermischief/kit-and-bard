package storage

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"slices"
)

func verifyPreparation(ctx context.Context, source *sql.DB, root string, report Preparation) (Preparation, error) {
	owners := []string{"foundation", "account", "library", "players"}
	if len(report.Owners) != len(owners) {
		return Preparation{}, errors.New("prepared checkpoint has incomplete owners")
	}
	for index, owner := range owners {
		if report.Owners[index].Owner != owner {
			return Preparation{}, errors.New("prepared checkpoint has unexpected owner")
		}
		if err := verifyPreparedOwner(ctx, source, root, report.Owners[index]); err != nil {
			return Preparation{}, err
		}
	}
	return report, nil
}

func verifyPreparedOwner(ctx context.Context, source *sql.DB, root string, evidence OwnerEvidence) error {
	path := filepath.Join(root, evidence.Owner+".db")
	// Refuse missing files and sidecars. Verification never creates/rebuilds a
	// supposedly complete database or silently falls back to another credential.
	if _, err := fingerprintSnapshot(ctx, path); err != nil {
		return err
	}
	target, err := openImmutableDatabase(ctx, path, declaredSchema(evidence.Owner))
	if err != nil {
		return err
	}
	defer func() { _ = target.Close() }()
	if err := checkPreparedSchema(ctx, target, evidence.Owner); err != nil {
		return err
	}
	tables := ownerCopyTables(evidence.Owner, source, target)
	want := make([]TableEvidence, 0, len(tables))
	for _, table := range tables {
		table.insert = nil // Source verification must never repair target records.
		expected, err := scanPreparedTable(ctx, table, true)
		if err != nil {
			return err
		}
		actual, err := scanPreparedTable(ctx, table, false)
		if err != nil || actual != expected {
			return errors.Join(err, errors.New("prepared target differs from frozen source"))
		}
		want = append(want, expected)
	}
	if !slices.Equal(want, evidence.Tables) {
		return errors.New("prepared checkpoint differs from verified content")
	}
	return checkPreparedIntegrity(ctx, target)
}
