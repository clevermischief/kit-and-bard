-- name: CachedCardDetail :one
SELECT body FROM card_details WHERE card_id = ? AND version = ?;

-- name: SaveCardDetail :exec
INSERT INTO card_details (card_id, version, body) VALUES (?, ?, ?)
ON CONFLICT(card_id) DO UPDATE SET version = excluded.version, body = excluded.body;


-- name: LibraryContentTitles :many
WITH current_details AS (
 SELECT d.card_id, d.body FROM card_details d JOIN library_cards c ON c.card_id = d.card_id
 WHERE c.current_member = 1 AND d.version = coalesce(c.changed_at, sqlc.arg(unknown_version))
), titles AS (
 SELECT d.card_id, CAST(ch.key AS INTEGER) + 1 AS chapter, 0 AS track,
 CAST(json_extract(ch.value, '$.title') AS TEXT) AS title
 FROM current_details d, json_each(d.body, '$.chapters') ch
 UNION ALL
 SELECT d.card_id, CAST(ch.key AS INTEGER) + 1 AS chapter, CAST(tr.key AS INTEGER) + 1 AS track,
 CAST(json_extract(tr.value, '$.title') AS TEXT) AS title
 FROM current_details d, json_each(d.body, '$.chapters') ch, json_each(ch.value, '$.tracks') tr
)
SELECT card_id, chapter, track, coalesce(title, '') AS title FROM titles
WHERE title IS NOT NULL AND length(trim(title)) > 0
LIMIT 50001;

-- name: CountCurrentCardDetails :one
SELECT count(*) FROM card_details d JOIN library_cards c ON c.card_id = d.card_id
WHERE c.current_member = 1 AND d.version = coalesce(c.changed_at, sqlc.arg(unknown_version));

-- name: LibraryIconUses :many
-- Every chapter and track icon on the library's current cards: a chapter's own icon,
-- and a track's when it differs from its chapter's. Card contents only, never listening.
WITH current_details AS (
 SELECT d.card_id, c.title AS card_title, coalesce(c.added_at, 0) AS added_at, d.body
 FROM card_details d JOIN library_cards c ON c.card_id = d.card_id
 WHERE c.current_member = 1
), uses AS (
 SELECT d.card_id, d.card_title, d.added_at,
  CAST(json_extract(ch.value, '$.title') AS TEXT) AS title,
  CAST(json_extract(ch.value, '$.icon_url') AS TEXT) AS icon_url
 FROM current_details d, json_each(d.body, '$.chapters') ch
 UNION ALL
 SELECT d.card_id, d.card_title, d.added_at,
  CAST(json_extract(tr.value, '$.title') AS TEXT) AS title,
  CAST(json_extract(tr.value, '$.icon_url') AS TEXT) AS icon_url
 FROM current_details d, json_each(d.body, '$.chapters') ch, json_each(ch.value, '$.tracks') tr
 WHERE coalesce(json_extract(tr.value, '$.icon_url'), '') <> coalesce(json_extract(ch.value, '$.icon_url'), '')
)
SELECT card_id, card_title, CAST(added_at AS INTEGER) AS added_at, coalesce(title, '') AS title, coalesce(icon_url, '') AS icon_url FROM uses
WHERE icon_url IS NOT NULL AND length(icon_url) > 0
LIMIT 50001;

-- name: CardChapterLengths :many
-- The chapters a finished card is judged by. seconds is 0 when a length is unknown.
SELECT d.card_id, CAST(coalesce(json_extract(ch.value, '$.key'), '') AS TEXT) AS chapter_key,
CAST(coalesce((SELECT CASE WHEN count(*) = count(json_extract(tr.value, '$.duration')) THEN sum(json_extract(tr.value, '$.duration')) END
 FROM json_each(ch.value, '$.tracks') tr), json_extract(ch.value, '$.duration'), 0) AS INTEGER) AS seconds
FROM card_details d, json_each(d.body, '$.chapters') ch
WHERE d.card_id IN (SELECT value FROM json_each(CAST(sqlc.arg(card_ids) AS TEXT)))
ORDER BY d.card_id, CAST(ch.key AS INTEGER);
