-- name: RelationshipRevision :one
SELECT revision FROM card_relationship_state WHERE id = 1;

-- name: ClaimRelationshipRevision :execrows
UPDATE card_relationship_state SET revision = revision + 1 WHERE id = 1 AND revision = ?;

-- name: RelationshipCards :many
SELECT c.card_id, c.title, c.kind, c.author, c.series,
 CAST(COALESCE((SELECT json_extract(j.value, '$.value') FROM json_each(d.body, '$.metadata') j WHERE json_extract(j.value, '$.key') = 'seriesorder' LIMIT 1), '') AS TEXT) AS provider_position,
 CAST(COALESCE(NULLIF(c.series, ''), (SELECT json_extract(j.value, '$.value') FROM json_each(d.body, '$.metadata') j WHERE json_extract(j.value, '$.key') = 'seriestitle' LIMIT 1), '') AS TEXT) AS provider_series,
 CAST(COALESCE((SELECT json_extract(j.value, '$.value') FROM json_each(d.body, '$.metadata') j WHERE json_extract(j.value, '$.key') = 'source_card' LIMIT 1), '') AS TEXT) AS source_id,
 COALESCE(v.work_key, '') AS work_key, COALESCE(s.mode, 'provider') AS series_mode, COALESCE(s.title, '') AS series_title, s.position,
 COALESCE(a.visibility, 'library') = 'archived' AS archived
FROM library_cards c
LEFT JOIN card_details d ON d.card_id = c.card_id AND d.version = COALESCE(c.changed_at, sqlc.arg(unknown_version))
LEFT JOIN card_version_members v ON v.card_id = c.card_id
LEFT JOIN card_series_settings s ON s.card_id = c.card_id
LEFT JOIN card_annotations a ON a.card_id = c.card_id
WHERE c.current_member = 1 ORDER BY c.card_id LIMIT 10001;

-- name: CardWorkKey :one
SELECT work_key FROM card_version_members WHERE card_id = ?;

-- name: CountVersionMembers :one
SELECT count(*) FROM card_version_members WHERE work_key = ?;

-- name: MergeVersionMembers :exec
UPDATE card_version_members SET work_key = sqlc.arg(new_key)
WHERE work_key = sqlc.arg(first_key) OR work_key = sqlc.arg(second_key);

-- name: SetVersionMember :exec
INSERT INTO card_version_members(card_id, work_key) VALUES (?, ?)
ON CONFLICT(card_id) DO UPDATE SET work_key = excluded.work_key;

-- name: RemoveVersionMember :exec
DELETE FROM card_version_members WHERE card_id = ?;

-- name: SetSeriesSetting :exec
INSERT INTO card_series_settings(card_id, mode, title, position) VALUES (?, ?, ?, ?)
ON CONFLICT(card_id) DO UPDATE SET mode = excluded.mode, title = excluded.title, position = excluded.position;
