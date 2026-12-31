-- Studio owner store. Drafts are revision-checked like routines.

-- name: SaveAudioRef :exec
INSERT INTO audio_refs (sha256, format, channels, duration, file_size, loudnorm, title, source, source_card_id, added_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (sha256) DO UPDATE SET format = excluded.format, channels = excluded.channels,
    duration = excluded.duration, file_size = excluded.file_size, loudnorm = excluded.loudnorm;

-- name: ListAudioRefs :many
SELECT * FROM audio_refs ORDER BY added_at DESC, sha256 LIMIT ?;

-- name: AudioRef :one
SELECT * FROM audio_refs WHERE sha256 = ?;

-- name: CreateDraft :one
INSERT INTO myo_drafts (revision, card_id, body, created_at, updated_at)
VALUES (1, ?, ?, sqlc.arg(now), sqlc.arg(now))
RETURNING id;

-- name: Draft :one
SELECT * FROM myo_drafts WHERE id = ?;

-- name: ListDrafts :many
SELECT id, revision, card_id, body, updated_at FROM myo_drafts ORDER BY updated_at DESC, id DESC LIMIT ?;

-- name: UpdateDraft :execrows
UPDATE myo_drafts SET body = ?, card_id = ?, revision = revision + 1, updated_at = sqlc.arg(now)
WHERE id = sqlc.arg(id) AND revision = sqlc.arg(revision);

-- name: DeleteDraft :execrows
DELETE FROM myo_drafts WHERE id = sqlc.arg(id) AND revision = sqlc.arg(revision);

-- name: SaveMYOCard :exec
INSERT INTO myo_cards (card_id, title, body, made_here, updated_at, indexed_at)
VALUES (?, ?, ?, ?, ?, ?)
ON CONFLICT (card_id) DO UPDATE SET title = excluded.title, body = excluded.body,
    made_here = max(myo_cards.made_here, excluded.made_here), updated_at = excluded.updated_at,
    indexed_at = excluded.indexed_at;

-- name: ListMYOCards :many
SELECT card_id, title, made_here, updated_at FROM myo_cards ORDER BY updated_at DESC, card_id;

-- name: MYOCard :one
SELECT * FROM myo_cards WHERE card_id = ?;

-- name: StudioDraftCount :one
SELECT count(*) FROM myo_drafts;

-- name: DraftExists :one
SELECT count(*) FROM myo_drafts WHERE id = ?;

-- name: MYOCardVersions :many
SELECT card_id, updated_at FROM myo_cards;

-- name: SaveIndexedMYOCard :exec
INSERT INTO myo_cards (card_id, title, body, made_here, updated_at, indexed_at, cover_url, editable)
VALUES (?, ?, ?, 0, ?, ?, ?, ?)
ON CONFLICT (card_id) DO UPDATE SET title = excluded.title, body = excluded.body, updated_at = excluded.updated_at,
    indexed_at = excluded.indexed_at, cover_url = excluded.cover_url, editable = excluded.editable;

-- name: DeleteMYOTracks :exec
DELETE FROM myo_tracks WHERE card_id = ?;

-- name: InsertMYOTrack :exec
INSERT INTO myo_tracks (card_id, position, chapter, chapter_key, chapter_title, label, track_key, title, kind,
    sha256, stream_url, format, channels, duration, file_size, icon, icon_url)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?);

-- name: ListLibraryCards :many
SELECT card_id, title, cover_url, editable, made_here, updated_at FROM myo_cards ORDER BY title COLLATE NOCASE, card_id;

-- name: ListMYOTracks :many
SELECT * FROM myo_tracks ORDER BY card_id, position;

-- name: CardMYOTracks :many
SELECT * FROM myo_tracks WHERE card_id = ? ORDER BY position;

-- name: DeleteMYOCard :exec
DELETE FROM myo_cards WHERE card_id = ?;

-- name: DeleteMYOCardVersion :exec
DELETE FROM myo_card_versions WHERE id = ?;

-- name: DraftForCard :many
SELECT id, revision, body, updated_at FROM myo_drafts WHERE card_id = ? ORDER BY updated_at DESC, id DESC LIMIT 1;

-- name: DeleteIconCatalog :exec
DELETE FROM icon_catalog WHERE source = ?;

-- name: InsertIconCatalog :exec
INSERT INTO icon_catalog (source, media_id, title, created_at) VALUES (?, ?, ?, ?)
ON CONFLICT (source, media_id) DO NOTHING;

-- name: SaveIconCatalogRead :exec
INSERT INTO icon_catalog_reads (source, read_at) VALUES (?, ?)
ON CONFLICT (source) DO UPDATE SET read_at = excluded.read_at;

-- name: ListIconCatalog :many
SELECT source, media_id, title, created_at FROM icon_catalog ORDER BY source, media_id;

-- name: ListIconCatalogReads :many
SELECT source, read_at FROM icon_catalog_reads;

-- name: SaveIconPixels :exec
INSERT INTO icon_pixels (media_id, hash, width, height, frames, first_frame, read_at) VALUES (?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (media_id) DO UPDATE SET hash = excluded.hash, width = excluded.width, height = excluded.height,
    frames = excluded.frames, first_frame = excluded.first_frame, read_at = excluded.read_at;

-- name: ListIconPixels :many
SELECT media_id, hash, width, height, frames, first_frame FROM icon_pixels;

-- name: ListIconPixelIDs :many
SELECT media_id FROM icon_pixels;

-- name: SaveIconName :exec
INSERT INTO icon_names (media_id, name, updated_at) VALUES (?, ?, ?)
ON CONFLICT (media_id) DO UPDATE SET name = excluded.name, updated_at = excluded.updated_at;

-- name: DeleteIconName :exec
DELETE FROM icon_names WHERE media_id = ?;

-- name: ListIconNames :many
SELECT media_id, name FROM icon_names;

-- name: CreateDrawing :one
INSERT INTO pixel_drawings (revision, name, kind, doc, preview, created_at, updated_at)
VALUES (1, ?, ?, ?, ?, sqlc.arg(now), sqlc.arg(now))
RETURNING id;

-- name: Drawing :one
SELECT id, revision, name, kind, doc, preview, updated_at FROM pixel_drawings WHERE id = ?;

-- name: ListDrawings :many
SELECT id, revision, name, kind, preview, updated_at FROM pixel_drawings ORDER BY updated_at DESC, id DESC LIMIT ?;

-- name: UpdateDrawing :execrows
UPDATE pixel_drawings SET name = ?, kind = ?, doc = ?, preview = ?, revision = revision + 1, updated_at = sqlc.arg(now)
WHERE id = sqlc.arg(id) AND revision = sqlc.arg(revision);

-- name: DeleteDrawing :execrows
DELETE FROM pixel_drawings WHERE id = sqlc.arg(id) AND revision = sqlc.arg(revision);

-- name: DrawingExists :one
SELECT count(*) FROM pixel_drawings WHERE id = ?;

-- name: DrawingCount :one
SELECT count(*) FROM pixel_drawings;

-- name: AddMedia :one
INSERT INTO studio_media (kind, name, content_type, bytes, sha256, created_at, used_at)
VALUES (?, ?, ?, ?, ?, sqlc.arg(now), sqlc.arg(now))
ON CONFLICT (kind, sha256) DO UPDATE SET used_at = excluded.used_at
RETURNING id, kind, name, content_type, bytes, sha256, created_at, used_at;

-- name: Media :one
SELECT id, kind, name, content_type, bytes, sha256, created_at, used_at FROM studio_media WHERE id = ?;

-- name: ListMedia :many
SELECT id, kind, name, content_type, bytes, sha256, created_at, used_at FROM studio_media ORDER BY used_at DESC, id DESC LIMIT ?;

-- name: DeleteMedia :execrows
DELETE FROM studio_media WHERE id = ?;

-- name: MediaShaCount :one
SELECT count(*) FROM studio_media WHERE sha256 = ?;

-- name: MediaBytes :one
SELECT CAST(coalesce(sum(bytes), 0) AS INTEGER) FROM (SELECT sha256, max(bytes) AS bytes FROM studio_media GROUP BY sha256);

-- name: MediaSettings :one
SELECT enabled, limit_bytes FROM studio_media_settings WHERE id = 1;

-- name: SaveMediaSettings :exec
INSERT INTO studio_media_settings (id, enabled, limit_bytes) VALUES (1, ?, ?)
ON CONFLICT (id) DO UPDATE SET enabled = excluded.enabled, limit_bytes = excluded.limit_bytes;

-- name: ConnectedServices :many
SELECT * FROM connected_services ORDER BY id;

-- name: ConnectedService :one
SELECT * FROM connected_services WHERE id = ?;

-- name: ConnectedServiceCount :one
SELECT count(*) FROM connected_services;

-- name: CreateConnectedService :one
INSERT INTO connected_services (name, host, features, grants, reports, secret, last_status, last_at, last_ok_at, created_at)
VALUES (?, ?, ?, ?, ?, ?, ?, sqlc.arg(now), sqlc.arg(now), sqlc.arg(now))
RETURNING id;

-- name: DeleteConnectedService :execrows
DELETE FROM connected_services WHERE id = ?;

-- name: RecordServiceWorked :execrows
UPDATE connected_services SET last_status = ?, features = ?, grants = ?, reports = ?, last_at = sqlc.arg(now), last_ok_at = sqlc.arg(now) WHERE id = sqlc.arg(id);

-- name: RecordServiceFailed :execrows
UPDATE connected_services SET last_status = ?, last_at = sqlc.arg(now) WHERE id = sqlc.arg(id);

-- name: SaveCopiedAudio :exec
INSERT INTO copied_audio (connection_id, item_id, piece_id, etag, loudnorm, title, parts, start_seconds, end_seconds, sha256, format, channels, duration, file_size, copied_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (connection_id, item_id, piece_id, etag, loudnorm) DO UPDATE SET
    title = excluded.title, parts = excluded.parts, start_seconds = excluded.start_seconds, end_seconds = excluded.end_seconds,
    sha256 = excluded.sha256, format = excluded.format, channels = excluded.channels, duration = excluded.duration,
    file_size = excluded.file_size, copied_at = excluded.copied_at;

-- name: CopiedAudioPiece :one
SELECT * FROM copied_audio
WHERE connection_id = ? AND item_id = ? AND piece_id = ? AND etag = ? AND loudnorm = ?;

-- name: CopiedAudioBySHA :one
SELECT * FROM copied_audio WHERE sha256 = ? ORDER BY copied_at DESC, id DESC LIMIT 1;

-- name: CopiedAudioOfItem :many
SELECT * FROM copied_audio WHERE connection_id = ? AND item_id = ? ORDER BY start_seconds, id LIMIT 4000;

-- name: SaveMadeAudio :exec
INSERT INTO made_audio (sha256, source_sha256, name, start_seconds, end_seconds, tempo, made_at)
VALUES (?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (sha256) DO UPDATE SET
    source_sha256 = excluded.source_sha256, name = excluded.name, start_seconds = excluded.start_seconds,
    end_seconds = excluded.end_seconds, tempo = excluded.tempo, made_at = excluded.made_at;

-- name: MadeAudioBySHA :one
SELECT m.sha256, m.source_sha256, m.name, m.start_seconds, m.end_seconds, m.tempo, m.made_at,
    CAST(coalesce((SELECT f.id FROM studio_media f WHERE f.kind = 'audio' AND f.sha256 = m.source_sha256), 0) AS INTEGER) AS media_id
FROM made_audio m WHERE m.sha256 = ?;

-- name: ReportSettings :many
SELECT * FROM service_report_settings ORDER BY connection_id;

-- name: SaveReportSettings :exec
INSERT INTO service_report_settings (connection_id, enabled, who, default_listener, offline, updated_at)
VALUES (?, ?, ?, ?, ?, ?)
ON CONFLICT (connection_id) DO UPDATE SET enabled = excluded.enabled, who = excluded.who,
    default_listener = excluded.default_listener, offline = excluded.offline, updated_at = excluded.updated_at;

-- name: QueueListeningReport :exec
INSERT INTO listening_reports (id, connection_id, item_id, body, created_at, next_at, attempts)
VALUES (?, ?, ?, ?, ?, ?, 0)
ON CONFLICT (id) DO NOTHING;

-- name: DueListeningReports :many
SELECT * FROM listening_reports WHERE next_at <= ? ORDER BY next_at, id LIMIT ?;

-- name: DelayListeningReport :exec
UPDATE listening_reports SET next_at = ?, attempts = attempts + 1 WHERE id = ?;

-- name: DeleteListeningReport :exec
DELETE FROM listening_reports WHERE id = ?;

-- name: PruneListeningReports :execrows
DELETE FROM listening_reports WHERE created_at < ?;

-- name: MYOTrackAudio :many
SELECT sha256 FROM myo_tracks
WHERE card_id = ? AND chapter_key = ? AND track_key = ? AND kind = 'audio' AND sha256 != ''
LIMIT 1;

-- name: SaveCover :one
INSERT INTO covers (design, content_type, image, created_at) VALUES (?, ?, ?, ?) RETURNING id;

-- name: Cover :one
SELECT * FROM covers WHERE id = ?;

-- name: CoverSentTo :one
SELECT id FROM covers WHERE sent_to = ? ORDER BY id DESC LIMIT 1;

-- name: SetCoverSent :execrows
UPDATE covers SET sent_to = ? WHERE id = ?;

-- name: SaveCoverPicture :exec
INSERT INTO cover_pictures (sha256, content_type, data, used_at) VALUES (?, ?, ?, ?)
ON CONFLICT (sha256) DO UPDATE SET used_at = excluded.used_at;

-- name: CoverPicture :one
SELECT content_type, data FROM cover_pictures WHERE sha256 = ?;

-- name: TouchCoverPicture :execrows
UPDATE cover_pictures SET used_at = ? WHERE sha256 = ?;

-- name: PruneCovers :exec
DELETE FROM covers WHERE covers.sent_to = '' AND covers.created_at < sqlc.arg(before)
    AND NOT EXISTS (SELECT 1 FROM myo_drafts WHERE json_extract(myo_drafts.body, '$.cover') = 'kept:' || covers.id);

-- name: PruneCoverPictures :exec
DELETE FROM cover_pictures WHERE cover_pictures.used_at < sqlc.arg(before)
    AND NOT EXISTS (SELECT 1 FROM covers WHERE instr(covers.design, cover_pictures.sha256) > 0);

-- name: SaveCoverSeries :exec
INSERT INTO cover_series (name_key, look, used_at) VALUES (?, ?, ?)
ON CONFLICT (name_key) DO UPDATE SET look = excluded.look, used_at = excluded.used_at;

-- name: ListCoverSeries :many
SELECT look FROM cover_series ORDER BY used_at DESC, name_key LIMIT ?;
