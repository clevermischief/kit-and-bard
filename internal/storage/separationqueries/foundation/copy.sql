-- name: ReadUsers :many
SELECT CAST(json_array(id) AS TEXT) AS cursor, CAST(json_object('id', id, 'tenant_id', tenant_id, 'name', name, 'role', role, 'password_hash', password_hash) AS TEXT) AS record FROM users WHERE id >= json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]') AND (CAST(sqlc.arg(first_page) AS INTEGER) = 1 OR id > json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]')) ORDER BY id LIMIT 256;

-- name: ClearUsers :exec
DELETE FROM users;

-- name: ImportUsers :exec
INSERT INTO users (id, tenant_id, name, role, password_hash) VALUES (json_extract(CAST(sqlc.arg(record) AS TEXT), '$.id'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.tenant_id'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.name'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.role'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.password_hash'));

-- name: ReadSessions :many
SELECT CAST(json_array(id_sha256) AS TEXT) AS cursor, CAST(json_object('id_sha256', id_sha256, 'tenant_id', tenant_id, 'user_id', user_id, 'created_at', created_at, 'expires_at', expires_at) AS TEXT) AS record FROM sessions WHERE id_sha256 >= json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]') AND (CAST(sqlc.arg(first_page) AS INTEGER) = 1 OR id_sha256 > json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]')) ORDER BY id_sha256 LIMIT 256;

-- name: ClearSessions :exec
DELETE FROM sessions;

-- name: ImportSessions :exec
INSERT INTO sessions (id_sha256, tenant_id, user_id, created_at, expires_at) VALUES (json_extract(CAST(sqlc.arg(record) AS TEXT), '$.id_sha256'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.tenant_id'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.user_id'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.created_at'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.expires_at'));

-- name: ReadCheckinSettings :many
SELECT CAST(json_array(id) AS TEXT) AS cursor, CAST(json_object('id', id, 'enabled', enabled, 'install_id', install_id, 'last_sent_at', last_sent_at, 'last_status', last_status, 'last_payload_json', last_payload_json) AS TEXT) AS record FROM checkin_settings WHERE id >= json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]') AND (CAST(sqlc.arg(first_page) AS INTEGER) = 1 OR id > json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]')) ORDER BY id LIMIT 256;

-- name: ClearCheckinSettings :exec
DELETE FROM checkin_settings;

-- name: ImportCheckinSettings :exec
INSERT INTO checkin_settings (id, enabled, install_id, last_sent_at, last_status, last_payload_json) VALUES (json_extract(CAST(sqlc.arg(record) AS TEXT), '$.id'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.enabled'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.install_id'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.last_sent_at'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.last_status'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.last_payload_json'));

-- name: ReadOAuthSettings :many
SELECT CAST(json_array(id) AS TEXT) AS cursor, CAST(json_object('id', id, 'players_mode', players_mode, 'players_client_id', players_client_id, 'studio_mode', studio_mode, 'studio_client_id', studio_client_id, 'redirect_uri', redirect_uri) AS TEXT) AS record FROM oauth_settings WHERE id >= json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]') AND (CAST(sqlc.arg(first_page) AS INTEGER) = 1 OR id > json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]')) ORDER BY id LIMIT 256;

-- name: ClearOAuthSettings :exec
DELETE FROM oauth_settings;

-- name: ImportOAuthSettings :exec
INSERT INTO oauth_settings (id, players_mode, players_client_id, studio_mode, studio_client_id, redirect_uri) VALUES (json_extract(CAST(sqlc.arg(record) AS TEXT), '$.id'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.players_mode'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.players_client_id'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.studio_mode'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.studio_client_id'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.redirect_uri'));
