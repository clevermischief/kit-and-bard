-- name: BookmarkSetting :one
SELECT CAST(sqlc.arg(card_id) AS TEXT) AS card_id,
CAST(COALESCE((SELECT enabled FROM bookmark_settings WHERE card_id=sqlc.arg(card_id)),0) AS INTEGER) AS enabled,
CAST(COALESCE((SELECT revision FROM bookmark_settings WHERE card_id=sqlc.arg(card_id)),0) AS INTEGER) AS revision;

-- name: SaveBookmarkSetting :execrows
INSERT INTO bookmark_settings(card_id, tenant_id, enabled, revision, enabled_at)
SELECT sqlc.arg(card_id), 'default', sqlc.arg(enabled), CAST(sqlc.arg(expected_revision) AS INTEGER)+1, sqlc.arg(now)
WHERE (CAST(sqlc.arg(expected_revision) AS INTEGER) = 0 OR EXISTS(SELECT 1 FROM bookmark_settings WHERE card_id = sqlc.arg(card_id)))
ON CONFLICT(card_id) DO UPDATE SET enabled=excluded.enabled, revision=excluded.revision, enabled_at=excluded.enabled_at
WHERE bookmark_settings.revision = excluded.revision-1;

-- name: VisibleBookmarkPoints :many
SELECT sqlc.embed(b), COALESCE(NULLIF(p.alias,''),p.name) AS player_name
FROM bookmark_points b JOIN players p ON p.device_id = b.player_id AND p.hidden = 0 AND p.active = 1
WHERE b.card_id = ? ORDER BY b.observed_at DESC, b.id DESC LIMIT 4;

-- name: SaveBookmarkPoint :exec
INSERT INTO bookmark_points(id,tenant_id,card_id,player_id,chapter_key,track_key,chapter_title,track_title,position,observed_at)
SELECT sqlc.arg(id), 'default', sqlc.arg(card_id), sqlc.arg(player_id), sqlc.arg(chapter_key), sqlc.arg(track_key), sqlc.arg(chapter_title), sqlc.arg(track_title), sqlc.arg(position), sqlc.arg(observed_at)
WHERE EXISTS(SELECT 1 FROM bookmark_settings s
WHERE s.card_id = sqlc.arg(card_id) AND s.enabled = 1 AND sqlc.arg(observed_at) >= s.enabled_at)
ON CONFLICT(id) DO UPDATE SET chapter_key=excluded.chapter_key,track_key=excluded.track_key,
chapter_title=excluded.chapter_title,track_title=excluded.track_title,position=excluded.position,observed_at=excluded.observed_at
WHERE excluded.observed_at > bookmark_points.observed_at AND excluded.card_id = bookmark_points.card_id AND excluded.player_id = bookmark_points.player_id;

-- name: PruneBookmarkPoints :exec
DELETE FROM bookmark_points WHERE bookmark_points.card_id = sqlc.arg(card_id) AND bookmark_points.id NOT IN
(SELECT x.id FROM bookmark_points x WHERE x.card_id = sqlc.arg(card_id) ORDER BY x.observed_at DESC, x.id DESC LIMIT 4);

-- name: LatestVisibleBookmarks :many
SELECT sqlc.embed(b), COALESCE(NULLIF(p.alias,''),p.name) AS player_name
FROM bookmark_points b JOIN players p ON p.device_id = b.player_id AND p.hidden = 0 AND p.active = 1
JOIN bookmark_settings s ON s.card_id = b.card_id AND s.enabled = 1
WHERE b.card_id IN (SELECT CAST(value AS TEXT) FROM json_each(CAST(sqlc.arg(card_ids) AS TEXT)))
AND b.id = (SELECT x.id FROM bookmark_points x JOIN players px ON px.device_id = x.player_id AND px.hidden = 0 AND px.active = 1
WHERE x.card_id = b.card_id ORDER BY x.observed_at DESC,x.id DESC LIMIT 1)
ORDER BY b.card_id LIMIT 10000;
