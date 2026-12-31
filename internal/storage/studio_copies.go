package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"kitandbard/internal/builder"
	"kitandbard/internal/storage/studiodb"
	"kitandbard/internal/studio"
	"kitandbard/internal/yoto"
)

// Where each piece copied from a connected service came from, in the Studio store.

func (s *Store) SaveCopied(ctx context.Context, c studio.Copied) error {
	parts, err := json.Marshal(c.Parts)
	if err != nil || c.Parts == nil {
		parts = []byte("[]")
	}
	return studiodb.New(s.tenant.write).SaveCopiedAudio(ctx, studiodb.SaveCopiedAudioParams{ConnectionID: c.Service, ItemID: c.Item,
		PieceID: c.Piece, Etag: c.ETag, Loudnorm: boolInt(c.Audio.Loudnorm), Title: c.Title, Parts: string(parts), StartSeconds: c.Start,
		EndSeconds: c.End, Sha256: c.Audio.SHA256, Format: c.Audio.Format, Channels: c.Audio.Channels, Duration: c.Audio.Duration,
		FileSize: c.Audio.FileSize, CopiedAt: c.CopiedAt.UnixMilli()})
}

func (s *Store) CopiedPiece(ctx context.Context, key studio.CopyKey) (studio.Copied, bool, error) {
	row, err := studiodb.New(s.tenant.read).CopiedAudioPiece(ctx, studiodb.CopiedAudioPieceParams{ConnectionID: key.Service, ItemID: key.Item,
		PieceID: key.Piece, Etag: key.ETag, Loudnorm: boolInt(key.Loudnorm)})
	if errors.Is(err, sql.ErrNoRows) {
		return studio.Copied{}, false, nil
	}
	if err != nil {
		return studio.Copied{}, false, err
	}
	copied, err := copiedFrom(row)
	return copied, err == nil, err
}

// CopiedByAudio is where the latest piece with this reference came from, if it was copied.
func (s *Store) CopiedByAudio(ctx context.Context, sha256 string) (studio.Copied, bool, error) {
	row, err := studiodb.New(s.tenant.read).CopiedAudioBySHA(ctx, sha256)
	if errors.Is(err, sql.ErrNoRows) {
		return studio.Copied{}, false, nil
	}
	if err != nil {
		return studio.Copied{}, false, err
	}
	copied, err := copiedFrom(row)
	return copied, err == nil, err
}

// CopiedOfTitle is every piece copied from one title, in order along its timeline.
func (s *Store) CopiedOfTitle(ctx context.Context, service int64, item string) ([]studio.Copied, error) {
	rows, err := studiodb.New(s.tenant.read).CopiedAudioOfItem(ctx, studiodb.CopiedAudioOfItemParams{ConnectionID: service, ItemID: item})
	if err != nil {
		return nil, err
	}
	out := make([]studio.Copied, 0, len(rows))
	for _, row := range rows {
		copied, err := copiedFrom(row)
		if err != nil {
			return nil, err
		}
		out = append(out, copied)
	}
	return out, nil
}

func copiedFrom(row studiodb.CopiedAudio) (studio.Copied, error) {
	var parts []int
	if err := json.Unmarshal([]byte(row.Parts), &parts); err != nil {
		return studio.Copied{}, errors.New("invalid copied audio parts")
	}
	return studio.Copied{Service: row.ConnectionID, Item: row.ItemID, Piece: row.PieceID, ETag: row.Etag, Title: row.Title, Parts: parts,
		Start: row.StartSeconds, End: row.EndSeconds, CopiedAt: time.UnixMilli(row.CopiedAt), Audio: builder.AudioRef{SHA256: row.Sha256,
			Format: row.Format, Channels: row.Channels, Duration: row.Duration, FileSize: row.FileSize, Loudnorm: row.Loudnorm == 1}}, nil
}

// CardTrackAudio is the reference an own card's track holds, as Studio knows the card: from
// the index of the household's own cards (myo_tracks), else from the body Studio pushed when
// it made the card, which holds "yoto:#<hash>" as written. false when Studio knows
// neither the card nor an uploaded track there.
func (s *Store) CardTrackAudio(ctx context.Context, card, chapter, track string) (string, bool, error) {
	q := studiodb.New(s.tenant.read)
	shas, err := q.MYOTrackAudio(ctx, studiodb.MYOTrackAudioParams{CardID: card, ChapterKey: chapter, TrackKey: track})
	if err != nil {
		return "", false, err
	}
	if len(shas) == 1 {
		return shas[0], true, nil
	}
	row, err := q.MYOCard(ctx, card)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	// A body read from Yoto is {"card": {...}}; one Studio pushed is the card itself.
	for _, body := range []string{row.Body, `{"card":` + row.Body + `}`} {
		if sources, err := yoto.ParseCardSources(json.RawMessage(body)); err == nil {
			if sha := sources[[2]string{chapter, track}].Audio; sha != "" {
				return sha, true, nil
			}
		}
	}
	return "", false, nil
}
