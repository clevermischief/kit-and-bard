-- name: LoadAnnotations :many
SELECT a.card_id, a.pinned, a.visibility, a.revision, length(a.notes) > 0 AS has_notes FROM card_annotations a JOIN library_cards c ON c.card_id = a.card_id
WHERE c.current_member = 1 ORDER BY a.card_id;

-- name: AnnotationCardPresent :one
SELECT EXISTS(SELECT 1 FROM library_cards WHERE card_id = ? AND current_member = 1);

-- name: SaveAnnotation :execrows
INSERT INTO card_annotations (card_id, tenant_id, pinned, notes, revision, visibility)
SELECT sqlc.arg(card_id), 'default', sqlc.arg(pinned), sqlc.arg(notes), CAST(sqlc.arg(expected_revision) AS INTEGER) + 1, sqlc.arg(visibility)
WHERE CAST(sqlc.arg(expected_revision) AS INTEGER) = 0 OR EXISTS (SELECT 1 FROM card_annotations WHERE card_id = sqlc.arg(card_id))
ON CONFLICT(card_id) DO UPDATE SET pinned=excluded.pinned, notes=excluded.notes, revision=excluded.revision, visibility=excluded.visibility
WHERE card_annotations.revision = excluded.revision - 1;


-- name: CardAnnotation :one
SELECT c.card_id, CAST(coalesce(a.pinned,0) AS INTEGER) AS pinned,
 CAST(coalesce(a.notes,'') AS TEXT) AS notes, CAST(coalesce(a.revision,0) AS INTEGER) AS revision, CAST(coalesce(a.visibility,'library') AS TEXT) AS visibility
FROM library_cards c LEFT JOIN card_annotations a ON a.card_id = c.card_id
WHERE c.card_id = ? AND c.current_member = 1;
