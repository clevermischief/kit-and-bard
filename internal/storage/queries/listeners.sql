-- name: ListenerProfiles :many
SELECT * FROM listener_profiles WHERE tenant_id = 'default' ORDER BY id;

-- name: ListenerProfile :one
SELECT * FROM listener_profiles WHERE tenant_id = 'default' AND id = ?;

-- name: ListenerPlayerLinks :many
SELECT listener_id, player_id FROM listener_players ORDER BY listener_id, player_id;

-- name: CountListenerProfiles :one
SELECT count(*) FROM listener_profiles WHERE tenant_id = 'default';

-- name: CreateListenerProfile :one
INSERT INTO listener_profiles (tenant_id, name, colour, revision) VALUES ('default', ?, ?, 1) RETURNING id;

-- name: UpdateListenerProfile :execrows
UPDATE listener_profiles SET name = ?, colour = ?, revision = revision + 1
WHERE tenant_id = 'default' AND id = ? AND revision = ?;

-- name: DeleteListenerProfile :execrows
DELETE FROM listener_profiles WHERE tenant_id = 'default' AND id = ?;

-- name: UnlinkListenerPlayers :exec
DELETE FROM listener_players WHERE listener_id = ?;

-- name: LinkListenerPlayer :exec
INSERT INTO listener_players (listener_id, player_id) VALUES (?, ?);

-- name: ListenerFavourites :many
SELECT listener_id, card_id FROM listener_favourites ORDER BY card_id, listener_id;

-- name: CountListenerFavourites :one
SELECT count(*) FROM listener_favourites WHERE listener_id = ? AND card_id <> ?;

-- name: ClearCardFavourites :exec
DELETE FROM listener_favourites WHERE card_id = ?;

-- name: AddListenerFavourite :exec
INSERT INTO listener_favourites (listener_id, card_id) VALUES (?, ?);

-- name: CardRatings :many
SELECT * FROM card_ratings WHERE tenant_id = 'default' ORDER BY card_id;

-- name: CardRatingRevision :one
SELECT revision FROM card_ratings WHERE tenant_id = 'default' AND card_id = ?;

-- name: SaveCardRating :exec
INSERT INTO card_ratings (card_id, tenant_id, stars, revision) VALUES (?, 'default', ?, 1)
ON CONFLICT (card_id) DO UPDATE SET stars = excluded.stars, revision = card_ratings.revision + 1;
