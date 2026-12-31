-- name: CardPhotoRefs :many
SELECT card_id, photo_key, preferred FROM card_photos;

-- name: CardPhotoBytes :one
SELECT jpeg FROM card_photos WHERE photo_key = ?;

-- name: InsertCardPhoto :execrows
INSERT INTO card_photos(card_id, photo_key, preferred, jpeg)
SELECT library_cards.card_id, sqlc.arg(photo_key), 1, sqlc.arg(jpeg) FROM library_cards
WHERE library_cards.card_id = sqlc.arg(card_id) AND current_member = 1
ON CONFLICT(card_id) DO NOTHING;

-- name: ReplaceCardPhoto :execrows
UPDATE card_photos SET photo_key = ?, jpeg = ?, preferred = 1 WHERE card_id = sqlc.arg(card_id) AND photo_key = sqlc.arg(previous_key);

-- name: ChooseCardPhoto :execrows
UPDATE card_photos SET photo_key = ?, preferred = ? WHERE card_id = sqlc.arg(card_id) AND photo_key = sqlc.arg(previous_key);

-- name: RemoveCardPhoto :execrows
DELETE FROM card_photos WHERE card_id = sqlc.arg(card_id) AND photo_key = sqlc.arg(previous_key);
