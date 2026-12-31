-- name: ExportLibraryAnchor :one
SELECT synced_at FROM library_state WHERE id=1;

-- name: ExportLibrary :many
SELECT CAST(substr(json_object('card_id', c.card_id, 'title', c.title, 'author', c.author,
  'series', c.series, 'kind', c.kind, 'duration', c.duration, 'added_at', c.earliest_added_at, 'changed_at', c.changed_at), 1, 32769) AS TEXT) AS record
 FROM library_cards c WHERE c.tenant_id = 'default' AND c.current_member = 1 AND c.card_id > sqlc.arg(after_key) ORDER BY c.card_id LIMIT 256;

-- name: ExportCardPreferences :many
SELECT CAST(substr(json_object('card_id', c.card_id, 'title', c.title,
  'pinned', json(CASE WHEN COALESCE(a.pinned, 0) = 1 THEN 'true' ELSE 'false' END),
  'notes', COALESCE(a.notes, ''), 'visibility', COALESCE(a.visibility, 'library'),
  'version_group', COALESCE(v.work_key, ''), 'series_mode', COALESCE(s.mode, 'provider'),
  'series_title', COALESCE(s.title, ''), 'series_position', s.position), 1, 32769) AS TEXT) AS record
 FROM library_cards c
 LEFT JOIN card_annotations a ON a.card_id = c.card_id
 LEFT JOIN card_version_members v ON v.card_id = c.card_id
 LEFT JOIN card_series_settings s ON s.card_id = c.card_id
 WHERE c.tenant_id = 'default' AND c.current_member = 1 AND c.card_id > sqlc.arg(after_key) ORDER BY c.card_id LIMIT 256;

-- name: ExportCurrentCards :many
SELECT card_id, title FROM library_cards
WHERE tenant_id='default' AND current_member=1 AND card_id > sqlc.arg(after_key)
ORDER BY card_id LIMIT 256;

-- name: ExportCardMetadata :many
SELECT card_id, title, current_member FROM library_cards
WHERE card_id IN (SELECT CAST(value AS TEXT) FROM json_each(CAST(sqlc.arg(card_ids) AS TEXT)))
ORDER BY card_id LIMIT 256;
