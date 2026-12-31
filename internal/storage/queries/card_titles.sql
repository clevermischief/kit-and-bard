-- name: LoadCardTitles :many
SELECT card_id, title, version_yoto, fetched_at FROM card_titles
WHERE tenant_id = 'default' ORDER BY fetched_at DESC, card_id LIMIT 512;

-- name: SaveCardTitle :exec
INSERT INTO card_titles (card_id, tenant_id, title, version_yoto, fetched_at)
VALUES (?, 'default', ?, ?, ?)
ON CONFLICT(card_id) DO UPDATE SET
    title = excluded.title, version_yoto = excluded.version_yoto, fetched_at = excluded.fetched_at;

-- name: PruneCardTitles :exec
DELETE FROM card_titles WHERE card_id IN (
    SELECT card_id FROM card_titles WHERE tenant_id = 'default'
    ORDER BY fetched_at DESC, card_id LIMIT -1 OFFSET 512
);
