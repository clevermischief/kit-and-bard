-- name: LoadLibraryCards :many
SELECT * FROM library_cards ORDER BY card_id;

-- name: LibrarySyncedAt :one
SELECT synced_at FROM library_state WHERE id = 1;

-- name: ClearLibraryCards :exec
DELETE FROM library_cards;

-- name: DeactivateLibraryCards :exec
UPDATE library_cards SET current_member = 0;

-- name: PruneLibraryCards :exec
DELETE FROM library_cards WHERE current_member = 0;

-- name: InsertLibraryCard :exec
INSERT INTO library_cards (card_id, tenant_id, title, cover_url, author, series, description, kind, duration, added_at, changed_at, played_at, first_seen, seen_after, gift_released, embargo_at, earliest_added_at)
VALUES (?, 'default', ?, ?, ?, ?, ?, ?, ?, ?, ?, ?,
 sqlc.arg(first_seen), sqlc.arg(seen_after), sqlc.arg(gift_released), sqlc.arg(embargo_at), sqlc.narg(earliest_added_at))
ON CONFLICT(card_id) DO UPDATE SET title=excluded.title, cover_url=excluded.cover_url,
author=excluded.author, series=excluded.series, description=excluded.description,
kind=excluded.kind, duration=excluded.duration, added_at=excluded.added_at,
earliest_added_at=min(coalesce(library_cards.earliest_added_at, excluded.earliest_added_at), excluded.earliest_added_at),
changed_at=excluded.changed_at, played_at=excluded.played_at, current_member=1;

-- name: SaveLibrarySyncedAt :exec
UPDATE library_state SET synced_at = ? WHERE id = 1;
