-- A cached, title-only reader. Never joins Players or triggers provider reads.
-- name: ReportCardMetadata :many
SELECT card_id, title FROM library_cards
WHERE card_id IN (SELECT CAST(value AS TEXT) FROM json_each(CAST(sqlc.arg(card_ids) AS TEXT)))
ORDER BY card_id LIMIT 256;
