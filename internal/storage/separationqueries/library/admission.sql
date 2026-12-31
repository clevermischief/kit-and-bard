-- name: AdmissionCards :many
SELECT c.card_id, c.title, CAST(COALESCE(a.pinned,0) AS INTEGER) AS pinned,
CAST(COALESCE(a.visibility,'library') = 'archived' AS INTEGER) AS archived
FROM library_cards c LEFT JOIN card_annotations a ON a.card_id = c.card_id
WHERE c.current_member = 1 AND (CAST(sqlc.arg(all_cards) AS INTEGER) = 1
OR c.card_id IN (SELECT CAST(value AS TEXT) FROM json_each(CAST(sqlc.arg(card_ids) AS TEXT))))
ORDER BY c.title COLLATE NOCASE, c.card_id LIMIT 10001;
