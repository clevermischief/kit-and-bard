-- name: ReadLibraryCards :many
SELECT CAST(json_array(card_id) AS TEXT) AS cursor, CAST(json_object('card_id', card_id, 'tenant_id', tenant_id, 'title', title, 'cover_url', cover_url, 'author', author, 'series', series, 'description', description, 'kind', kind, 'duration', duration, 'added_at', added_at, 'earliest_added_at', earliest_added_at, 'changed_at', changed_at, 'current_member', current_member, 'first_seen', first_seen, 'seen_after', seen_after, 'gift_released', gift_released, 'hold_after', hold_after, 'embargo_at', embargo_at) AS TEXT) AS record FROM library_cards WHERE card_id >= json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]') AND (CAST(sqlc.arg(first_page) AS INTEGER) = 1 OR card_id > json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]')) ORDER BY card_id LIMIT 256;

-- name: ClearLibraryCards :exec
DELETE FROM library_cards;

-- name: ImportLibraryCards :exec
INSERT INTO library_cards (card_id, tenant_id, title, cover_url, author, series, description, kind, duration, added_at, earliest_added_at, changed_at, current_member, first_seen, seen_after, gift_released, hold_after, embargo_at) VALUES (json_extract(CAST(sqlc.arg(record) AS TEXT), '$.card_id'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.tenant_id'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.title'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.cover_url'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.author'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.series'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.description'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.kind'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.duration'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.added_at'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.earliest_added_at'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.changed_at'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.current_member'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.first_seen'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.seen_after'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.gift_released'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.hold_after'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.embargo_at'));

-- name: ReadLibraryState :many
SELECT CAST(json_array(id) AS TEXT) AS cursor, CAST(json_object('id', id, 'synced_at', synced_at, 'quarantine_disabled', quarantine_disabled, 'embargo_scope', embargo_scope, 'embargo_release', embargo_release, 'embargo_days', embargo_days) AS TEXT) AS record FROM library_state WHERE id >= json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]') AND (CAST(sqlc.arg(first_page) AS INTEGER) = 1 OR id > json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]')) ORDER BY id LIMIT 256;

-- name: ClearLibraryState :exec
DELETE FROM library_state;

-- name: ImportLibraryState :exec
INSERT INTO library_state (id, synced_at, quarantine_disabled, embargo_scope, embargo_release, embargo_days) VALUES (json_extract(CAST(sqlc.arg(record) AS TEXT), '$.id'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.synced_at'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.quarantine_disabled'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.embargo_scope'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.embargo_release'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.embargo_days'));

-- name: ReadCardDetails :many
SELECT CAST(json_array(card_id) AS TEXT) AS cursor, CAST(json_object('card_id', card_id, 'version', version, 'body', body) AS TEXT) AS record FROM card_details WHERE card_id >= json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]') AND (CAST(sqlc.arg(first_page) AS INTEGER) = 1 OR card_id > json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]')) ORDER BY card_id LIMIT 1;

-- name: ClearCardDetails :exec
DELETE FROM card_details;

-- name: ImportCardDetails :exec
INSERT INTO card_details (card_id, version, body) VALUES (json_extract(CAST(sqlc.arg(record) AS TEXT), '$.card_id'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.version'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.body'));

-- name: ReadCardAnnotations :many
SELECT CAST(json_array(card_id) AS TEXT) AS cursor, CAST(json_object('card_id', card_id, 'tenant_id', tenant_id, 'pinned', pinned, 'notes', notes, 'revision', revision, 'visibility', visibility) AS TEXT) AS record FROM card_annotations WHERE card_id >= json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]') AND (CAST(sqlc.arg(first_page) AS INTEGER) = 1 OR card_id > json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]')) ORDER BY card_id LIMIT 256;

-- name: ClearCardAnnotations :exec
DELETE FROM card_annotations;

-- name: ImportCardAnnotations :exec
INSERT INTO card_annotations (card_id, tenant_id, pinned, notes, revision, visibility) VALUES (json_extract(CAST(sqlc.arg(record) AS TEXT), '$.card_id'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.tenant_id'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.pinned'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.notes'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.revision'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.visibility'));

-- name: ReadCardRelationshipState :many
SELECT CAST(json_array(id) AS TEXT) AS cursor, CAST(json_object('id', id, 'revision', revision) AS TEXT) AS record FROM card_relationship_state WHERE id >= json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]') AND (CAST(sqlc.arg(first_page) AS INTEGER) = 1 OR id > json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]')) ORDER BY id LIMIT 256;

-- name: ClearCardRelationshipState :exec
DELETE FROM card_relationship_state;

-- name: ImportCardRelationshipState :exec
INSERT INTO card_relationship_state (id, revision) VALUES (json_extract(CAST(sqlc.arg(record) AS TEXT), '$.id'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.revision'));

-- name: ReadCardVersionMembers :many
SELECT CAST(json_array(card_id) AS TEXT) AS cursor, CAST(json_object('card_id', card_id, 'work_key', work_key) AS TEXT) AS record FROM card_version_members WHERE card_id >= json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]') AND (CAST(sqlc.arg(first_page) AS INTEGER) = 1 OR card_id > json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]')) ORDER BY card_id LIMIT 256;

-- name: ClearCardVersionMembers :exec
DELETE FROM card_version_members;

-- name: ImportCardVersionMembers :exec
INSERT INTO card_version_members (card_id, work_key) VALUES (json_extract(CAST(sqlc.arg(record) AS TEXT), '$.card_id'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.work_key'));

-- name: ReadCardSeriesSettings :many
SELECT CAST(json_array(card_id) AS TEXT) AS cursor, CAST(json_object('card_id', card_id, 'mode', mode, 'title', title, 'position', position) AS TEXT) AS record FROM card_series_settings WHERE card_id >= json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]') AND (CAST(sqlc.arg(first_page) AS INTEGER) = 1 OR card_id > json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]')) ORDER BY card_id LIMIT 256;

-- name: ClearCardSeriesSettings :exec
DELETE FROM card_series_settings;

-- name: ImportCardSeriesSettings :exec
INSERT INTO card_series_settings (card_id, mode, title, position) VALUES (json_extract(CAST(sqlc.arg(record) AS TEXT), '$.card_id'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.mode'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.title'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.position'));
