package storage

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"log/slog"

	"kitandbard/internal/library"
	"kitandbard/internal/storage/cutoverdb"
	"kitandbard/internal/yoto"
)

type copyCursor struct {
	key   string
	first int64
}

type copyRecord struct{ cursor, raw string }

func (copyRecord) LogValue() slog.Value { return slog.StringValue("[REDACTED]") }

type copyReader func(context.Context, copyCursor) ([]copyRecord, error)

type preparedTable struct {
	name     string
	initial  string
	pageSize int
	source   copyReader
	target   copyReader
	clear    func(context.Context) error
	insert   func(context.Context, string) error
}

// TableEvidence describes private operator verification, never a logical export.
type TableEvidence struct {
	Table  string `json:"table"`
	Rows   int64  `json:"rows"`
	SHA256 string `json:"sha256"`
}

func projectCopyPage[T any](rows []T, err error, project func(T) copyRecord) ([]copyRecord, error) {
	if err != nil {
		return nil, err
	}
	result := make([]copyRecord, 0, len(rows))
	for _, row := range rows {
		result = append(result, project(row))
	}
	return result, nil
}

func copyPreparedOwner(ctx context.Context, source *sql.DB, target *database, owner string) ([]TableEvidence, error) {
	tx, err := target.write.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	tables := ownerCopyTables(owner, source, tx)
	// Delete children first. A restart rebuilds the entire unactivated owner
	// transaction from the same immutable source, never from a partial target.
	for i := len(tables) - 1; i >= 0; i-- {
		if err := tables[i].clear(ctx); err != nil {
			return nil, err
		}
	}
	evidence := make([]TableEvidence, 0, len(tables))
	for _, table := range tables {
		want, err := scanPreparedTable(ctx, table, true)
		if err != nil {
			return nil, fmt.Errorf("copy %s: %w", table.name, err)
		}
		got, err := scanPreparedTable(ctx, table, false)
		if err != nil || got != want {
			return nil, fmt.Errorf("verify %s: %w", table.name, errors.Join(err, errors.New("owner copy differs")))
		}
		evidence = append(evidence, want)
	}
	if err := checkPreparedIntegrity(ctx, tx); err != nil {
		return nil, err
	}
	return evidence, tx.Commit()
}

func scanPreparedTable(ctx context.Context, table preparedTable, copying bool) (TableEvidence, error) {
	scan := preparedScan{table: table, copying: copying, digest: sha256.New(), result: TableEvidence{Table: table.name}}
	cursor := copyCursor{key: table.initial, first: 1}
	read := table.target
	if copying {
		read = table.source
	}
	for {
		rows, err := read(ctx, cursor)
		if err != nil {
			return scan.result, err
		}
		for _, row := range rows {
			if err := scan.accept(ctx, row.raw); err != nil {
				return scan.result, err
			}
			cursor = copyCursor{key: row.cursor}
		}
		if len(rows) < table.pageSize {
			scan.result.SHA256 = hex.EncodeToString(scan.digest.Sum(nil))
			return scan.result, nil
		}
	}
}

type preparedScan struct {
	table   preparedTable
	copying bool
	digest  hash.Hash
	result  TableEvidence
}

func (s *preparedScan) accept(ctx context.Context, raw string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	var err error
	if s.copying {
		raw, err = s.insertRecord(ctx, raw)
		if err != nil {
			return err
		}
	}
	normalized, err := normalizePreparedRecord(raw)
	if err != nil {
		return err
	}
	_, _ = s.digest.Write(normalized)
	_, _ = s.digest.Write([]byte{'\n'})
	s.result.Rows++
	return nil
}

func (s *preparedScan) insertRecord(ctx context.Context, raw string) (string, error) {
	projected, err := prepareRecord(s.table.name, raw)
	if err != nil {
		return "", err
	}
	if s.table.insert != nil {
		if err := s.table.insert(ctx, projected); err != nil {
			return "", err
		}
	}
	return projected, nil
}

func prepareRecord(table, raw string) (string, error) {
	if table != "card_details" {
		return raw, nil
	}
	var record struct {
		CardID  string `json:"card_id"`
		Version int64  `json:"version"`
		Body    string `json:"body"`
	}
	if json.Unmarshal([]byte(raw), &record) != nil {
		return "", errors.New("invalid cached metadata record")
	}
	var detail yoto.CardDetail
	if len(record.Body) > 2<<20 || json.Unmarshal([]byte(record.Body), &detail) != nil || detail.Card.ID != record.CardID {
		return "", errors.New("invalid cached card metadata")
	}
	body, err := json.Marshal(library.MetadataFromDetail(detail))
	if err != nil {
		return "", errors.New("cannot project cached card metadata")
	}
	record.Body = string(body)
	output, err := json.Marshal(record)
	return string(output), err
}

func normalizePreparedRecord(raw string) ([]byte, error) {
	if len(raw) > 16<<20 {
		return nil, errors.New("prepared record exceeds limit")
	}
	decoder := json.NewDecoder(bytes.NewBufferString(raw))
	decoder.UseNumber() // Preserve SQLite's full signed integer range.
	var value map[string]any
	if err := decoder.Decode(&value); err != nil {
		return nil, errors.New("invalid prepared record")
	}
	return json.Marshal(value)
}

func checkPreparedIntegrity(ctx context.Context, tx cutoverdb.DBTX) error {
	var check string
	if err := tx.QueryRowContext(ctx, mustSQL("sql/quick-check.sql")).Scan(&check); err != nil || check != "ok" {
		return errors.Join(err, errors.New("prepared store integrity check failed"))
	}
	var violations int
	if err := tx.QueryRowContext(ctx, mustSQL("sql/foreign-key-check.sql")).Scan(&violations); err != nil || violations != 0 {
		return errors.Join(err, errors.New("prepared store foreign-key check failed"))
	}
	return nil
}
