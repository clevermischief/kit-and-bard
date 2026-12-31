-- name: GetOAuthSettings :one
SELECT id, players_mode, players_client_id, studio_mode, studio_client_id, redirect_uri
FROM oauth_settings
WHERE id = 1;

-- name: SaveOAuthSettings :exec
UPDATE oauth_settings
SET players_mode = sqlc.arg(players_mode),
    players_client_id = sqlc.arg(players_client_id),
    studio_mode = sqlc.arg(studio_mode),
    studio_client_id = sqlc.arg(studio_client_id),
    redirect_uri = sqlc.arg(redirect_uri)
WHERE id = 1;
