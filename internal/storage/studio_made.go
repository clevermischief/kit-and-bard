package storage

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"kitandbard/internal/storage/studiodb"
	"kitandbard/internal/studio"
)

// What Studio made each piece of audio from, in the Studio store.

func (s *Store) SaveMade(ctx context.Context, m studio.Made) error {
	return studiodb.New(s.tenant.write).SaveMadeAudio(ctx, studiodb.SaveMadeAudioParams{Sha256: m.Audio, SourceSha256: m.Source, Name: m.Name,
		StartSeconds: m.Start, EndSeconds: m.End, Tempo: int64(m.Tempo), MadeAt: m.MadeAt.UnixMilli()})
}

// MadeByAudio is what the audio with this reference was made from, if Studio made it. Media
// is the file's row in Studio files while a file with that content is still kept as audio.
func (s *Store) MadeByAudio(ctx context.Context, sha256 string) (studio.Made, bool, error) {
	row, err := studiodb.New(s.tenant.read).MadeAudioBySHA(ctx, sha256)
	if errors.Is(err, sql.ErrNoRows) {
		return studio.Made{}, false, nil
	}
	if err != nil {
		return studio.Made{}, false, err
	}
	return studio.Made{Audio: row.Sha256, Source: row.SourceSha256, Media: row.MediaID, Name: row.Name, Start: row.StartSeconds,
		End: row.EndSeconds, Tempo: int(row.Tempo), MadeAt: time.UnixMilli(row.MadeAt)}, true, nil
}
