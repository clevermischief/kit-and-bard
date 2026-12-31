-- name: GetEmbargoSettings :one
SELECT quarantine_disabled, embargo_scope, embargo_release, embargo_days FROM library_state WHERE id = 1;

-- name: SetLibraryQuarantineDisabled :exec
UPDATE library_state SET quarantine_disabled = sqlc.arg(disabled) WHERE id = 1;

-- name: ReleaseLibraryGift :execrows
UPDATE library_cards SET gift_released = 1, hold_after = 0
WHERE card_id = sqlc.arg(card_id) AND current_member = 1 AND first_seen = sqlc.arg(first_seen);

-- name: HoldLibraryGift :execrows
UPDATE library_cards SET
 hold_after = CASE WHEN gift_released = 0 AND hold_after > 0 THEN hold_after ELSE sqlc.arg(held_at) END,
 embargo_at = CASE WHEN gift_released = 0 THEN embargo_at ELSE 0 END, gift_released = 0
WHERE card_id = sqlc.arg(card_id) AND current_member = 1 AND first_seen = sqlc.arg(first_seen);

-- name: ReleasePlayedGifts :execrows
UPDATE library_cards SET gift_released = 1
WHERE current_member = 1 AND gift_released = 0
AND embargo_at = 0 AND (seen_after > 0 OR hold_after > 0)
AND EXISTS (
 SELECT 1 FROM json_each(CAST(sqlc.arg(plays) AS TEXT)) p
 WHERE p.key = library_cards.card_id AND p.value > seen_after AND p.value > hold_after AND p.value >= coalesce(added_at, 0)
);

-- name: SaveEmbargoPolicy :exec
UPDATE library_state SET embargo_scope = ?, embargo_release = ?, embargo_days = ? WHERE id = 1;

-- name: SetCardEmbargo :execrows
UPDATE library_cards SET gift_released = 0, hold_after = sqlc.arg(held_at), embargo_at = sqlc.arg(reveal_at)
WHERE current_member = 1 AND card_id = sqlc.arg(card_id) AND first_seen = sqlc.arg(first_seen)
AND CASE WHEN gift_released = 0 AND (seen_after > 0 OR hold_after > 0) THEN embargo_at ELSE -2 END = CAST(sqlc.arg(expected) AS INTEGER);

-- name: ExpireEmbargoes :exec
UPDATE library_cards SET gift_released = 1, hold_after = 0
WHERE gift_released = 0 AND embargo_at > 0 AND embargo_at <= sqlc.arg(now_ms);
