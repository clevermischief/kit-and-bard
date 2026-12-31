package storage

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"strings"

	"kitandbard/internal/relationships"
	"kitandbard/internal/storage/librarydb"
)

func (s *Store) Relationships(ctx context.Context, id string, unknownVersion int64) (relationships.RelationshipView, error) {
	tx, err := s.tenant.read.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return relationships.RelationshipView{}, err
	}
	defer func() { _ = tx.Rollback() }()
	v, err := relationshipView(ctx, librarydb.New(tx), id, unknownVersion)
	if err != nil {
		return v, err
	}
	return v, tx.Commit()
}

func relationshipView(ctx context.Context, q *librarydb.Queries, id string, unknownVersion int64) (relationships.RelationshipView, error) {
	revision, err := q.RelationshipRevision(ctx)
	if err != nil {
		return relationships.RelationshipView{}, err
	}
	rows, err := q.RelationshipCards(ctx, unknownVersion)
	if err != nil {
		return relationships.RelationshipView{}, err
	}
	if len(rows) > 10000 {
		return relationships.RelationshipView{}, relationships.ErrInvalid
	}
	records := make([]relationships.Record, 0, len(rows))
	for _, r := range rows {
		records = append(records, relationships.Record{
			Card:   relationships.RelatedCard{ID: r.CardID, Title: r.Title, Kind: r.Kind, Archived: r.Archived},
			Author: r.Author, ProviderSeries: r.ProviderSeries, ProviderPosition: r.ProviderPosition, SourceID: r.SourceID, WorkKey: r.WorkKey,
			Setting: relationships.SeriesSetting{Mode: r.SeriesMode, Title: r.SeriesTitle, Position: optionalInt(r.Position)},
		})
	}
	return relationships.Project(records, id, revision)
}

func (s *Store) ChangeRelationships(ctx context.Context, c relationships.RelationshipChange, unknownVersion int64) (relationships.RelationshipView, error) {
	if !relationships.ValidChange(c) {
		return relationships.RelationshipView{}, relationships.ErrInvalid
	}
	tx, err := s.tenant.write.BeginTx(ctx, nil)
	if err != nil {
		return relationships.RelationshipView{}, err
	}
	defer func() { _ = tx.Rollback() }()
	q := librarydb.New(tx)
	if err := relationshipMembership(ctx, q, c); err != nil {
		return relationships.RelationshipView{}, err
	}
	claimed, err := q.ClaimRelationshipRevision(ctx, c.Revision)
	if err != nil {
		return relationships.RelationshipView{}, err
	}
	if claimed != 1 {
		return relationships.RelationshipView{}, relationships.ErrConflict
	}
	if err := writeRelationship(ctx, q, c); err != nil {
		return relationships.RelationshipView{}, err
	}
	v, err := relationshipView(ctx, q, c.CardID, unknownVersion)
	if err != nil {
		return v, err
	}
	return v, tx.Commit()
}

func relationshipMembership(ctx context.Context, q *librarydb.Queries, c relationships.RelationshipChange) error {
	ids := []string{c.CardID}
	if c.Action == "link" {
		ids = append(ids, c.TargetID)
	}
	for _, id := range ids {
		present, err := q.AnnotationCardPresent(ctx, id)
		if err != nil {
			return err
		}
		if !present {
			return relationships.ErrMissing
		}
	}
	return nil
}

func writeRelationship(ctx context.Context, q *librarydb.Queries, c relationships.RelationshipChange) error {
	switch c.Action {
	case "series":
		return q.SetSeriesSetting(ctx, librarydb.SetSeriesSettingParams{CardID: c.CardID, Mode: c.Setting.Mode, Title: strings.TrimSpace(c.Setting.Title), Position: nullableInt(c.Setting.Position)})
	case "unlink":
		return q.RemoveVersionMember(ctx, c.CardID)
	default:
		return mergeVersions(ctx, q, c)
	}
}

func versionGroup(ctx context.Context, q *librarydb.Queries, id string) (string, int64, error) {
	key, err := q.CardWorkKey(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", 1, nil
	}
	if err != nil {
		return "", 0, err
	}
	count, err := q.CountVersionMembers(ctx, key)
	return key, count, err
}

func mergeVersions(ctx context.Context, q *librarydb.Queries, c relationships.RelationshipChange) error {
	first, count, err := versionGroup(ctx, q, c.CardID)
	if err != nil {
		return err
	}
	second, other, err := versionGroup(ctx, q, c.TargetID)
	if err != nil {
		return err
	}
	if first != "" && first == second {
		return nil
	}
	if count+other > 100 {
		return relationships.ErrInvalid
	}
	key := "work-" + strconv.FormatInt(c.Revision+1, 10)
	if err := q.MergeVersionMembers(ctx, librarydb.MergeVersionMembersParams{NewKey: key, FirstKey: first, SecondKey: second}); err != nil {
		return err
	}
	for _, id := range []string{c.CardID, c.TargetID} {
		if err := q.SetVersionMember(ctx, librarydb.SetVersionMemberParams{CardID: id, WorkKey: key}); err != nil {
			return err
		}
	}
	return nil
}
