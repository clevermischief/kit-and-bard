-- name: ReadSettings :many
SELECT CAST(json_array(tenant_id, key) AS TEXT) AS cursor, CAST(json_object('tenant_id', tenant_id, 'key', key, 'value', value) AS TEXT) AS record FROM settings WHERE (tenant_id, key) >= (json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]'), json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[1]')) AND (CAST(sqlc.arg(first_page) AS INTEGER) = 1 OR (tenant_id, key) > (json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]'), json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[1]'))) ORDER BY tenant_id, key LIMIT 256;

-- name: ClearSettings :exec
DELETE FROM settings;

-- name: ImportSettings :exec
INSERT INTO settings (tenant_id, key, value) VALUES (json_extract(CAST(sqlc.arg(record) AS TEXT), '$.tenant_id'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.key'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.value'));

-- name: ReadPlayerCollection :many
SELECT CAST(json_array(id) AS TEXT) AS cursor, CAST(json_object('id', id, 'tenant_id', tenant_id, 'revision', revision) AS TEXT) AS record FROM player_collection WHERE id >= json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]') AND (CAST(sqlc.arg(first_page) AS INTEGER) = 1 OR id > json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]')) ORDER BY id LIMIT 256;

-- name: ClearPlayerCollection :exec
DELETE FROM player_collection;

-- name: ImportPlayerCollection :exec
INSERT INTO player_collection (id, tenant_id, revision) VALUES (json_extract(CAST(sqlc.arg(record) AS TEXT), '$.id'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.tenant_id'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.revision'));

-- name: ReadPlayers :many
SELECT CAST(json_array(device_id) AS TEXT) AS cursor, CAST(json_object('device_id', device_id, 'tenant_id', tenant_id, 'name', name, 'product_type', product_type, 'alias', alias, 'sort_order', sort_order, 'hidden', hidden, 'active', active, 'last_card_id', last_card_id, 'battery', battery, 'charging', charging, 'volume', volume, 'observed_at', observed_at, 'last_card_version_yoto', last_card_version_yoto, 'shell_colour', shell_colour, 'history_paused', history_paused, 'history_revision', history_revision) AS TEXT) AS record FROM players WHERE device_id >= json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]') AND (CAST(sqlc.arg(first_page) AS INTEGER) = 1 OR device_id > json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]')) ORDER BY device_id LIMIT 256;

-- name: ClearPlayers :exec
DELETE FROM players;

-- name: ImportPlayers :exec
INSERT INTO players (device_id, tenant_id, name, product_type, alias, sort_order, hidden, active, last_card_id, battery, charging, volume, observed_at, last_card_version_yoto, shell_colour, history_paused, history_revision) VALUES (json_extract(CAST(sqlc.arg(record) AS TEXT), '$.device_id'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.tenant_id'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.name'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.product_type'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.alias'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.sort_order'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.hidden'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.active'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.last_card_id'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.battery'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.charging'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.volume'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.observed_at'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.last_card_version_yoto'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.shell_colour'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.history_paused'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.history_revision'));

-- name: ReadCardTitles :many
SELECT CAST(json_array(card_id) AS TEXT) AS cursor, CAST(json_object('card_id', card_id, 'tenant_id', tenant_id, 'title', title, 'version_yoto', version_yoto, 'fetched_at', fetched_at) AS TEXT) AS record FROM card_titles WHERE card_id >= json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]') AND (CAST(sqlc.arg(first_page) AS INTEGER) = 1 OR card_id > json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]')) ORDER BY card_id LIMIT 256;

-- name: ClearCardTitles :exec
DELETE FROM card_titles;

-- name: ImportCardTitles :exec
INSERT INTO card_titles (card_id, tenant_id, title, version_yoto, fetched_at) VALUES (json_extract(CAST(sqlc.arg(record) AS TEXT), '$.card_id'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.tenant_id'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.title'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.version_yoto'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.fetched_at'));

-- name: ReadListeningHistory :many
SELECT CAST(json_array(id) AS TEXT) AS cursor, CAST(json_object('id', id, 'tenant_id', tenant_id, 'player_id', player_id, 'card_id', card_id, 'chapter_key', chapter_key, 'track_key', track_key, 'chapter_title', chapter_title, 'track_title', track_title, 'started_at', started_at, 'ended_at', ended_at, 'playback_source', playback_source, 'source_started_at', source_started_at, 'insertion_observed_at', insertion_observed_at, 'paused_at', paused_at, 'resumed_at', resumed_at, 'play_send_id', play_send_id, 'book_place', book_place) AS TEXT) AS record FROM listening_history WHERE id >= json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]') AND (CAST(sqlc.arg(first_page) AS INTEGER) = 1 OR id > json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]')) ORDER BY id LIMIT 256;

-- name: ClearListeningHistory :exec
DELETE FROM listening_history;

-- name: ImportListeningHistory :exec
INSERT INTO listening_history (id, tenant_id, player_id, card_id, chapter_key, track_key, chapter_title, track_title, started_at, ended_at, playback_source, source_started_at, insertion_observed_at, paused_at, resumed_at, play_send_id, book_place) VALUES (json_extract(CAST(sqlc.arg(record) AS TEXT), '$.id'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.tenant_id'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.player_id'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.card_id'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.chapter_key'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.track_key'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.chapter_title'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.track_title'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.started_at'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.ended_at'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.playback_source'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.source_started_at'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.insertion_observed_at'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.paused_at'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.resumed_at'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.play_send_id'), COALESCE(json_extract(CAST(sqlc.arg(record) AS TEXT), '$.book_place'), ''));

-- name: ReadBookmarkSettings :many
SELECT CAST(json_array(card_id) AS TEXT) AS cursor, CAST(json_object('card_id', card_id, 'tenant_id', tenant_id, 'enabled', enabled, 'revision', revision, 'enabled_at', enabled_at) AS TEXT) AS record FROM bookmark_settings WHERE card_id >= json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]') AND (CAST(sqlc.arg(first_page) AS INTEGER) = 1 OR card_id > json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]')) ORDER BY card_id LIMIT 256;

-- name: ClearBookmarkSettings :exec
DELETE FROM bookmark_settings;

-- name: ImportBookmarkSettings :exec
INSERT INTO bookmark_settings (card_id, tenant_id, enabled, revision, enabled_at) VALUES (json_extract(CAST(sqlc.arg(record) AS TEXT), '$.card_id'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.tenant_id'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.enabled'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.revision'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.enabled_at'));

-- name: ReadBookmarkPoints :many
SELECT CAST(json_array(id) AS TEXT) AS cursor, CAST(json_object('id', id, 'tenant_id', tenant_id, 'card_id', card_id, 'player_id', player_id, 'chapter_key', chapter_key, 'track_key', track_key, 'chapter_title', chapter_title, 'track_title', track_title, 'position', position, 'observed_at', observed_at) AS TEXT) AS record FROM bookmark_points WHERE id >= json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]') AND (CAST(sqlc.arg(first_page) AS INTEGER) = 1 OR id > json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]')) ORDER BY id LIMIT 256;

-- name: ClearBookmarkPoints :exec
DELETE FROM bookmark_points;

-- name: ImportBookmarkPoints :exec
INSERT INTO bookmark_points (id, tenant_id, card_id, player_id, chapter_key, track_key, chapter_title, track_title, position, observed_at) VALUES (json_extract(CAST(sqlc.arg(record) AS TEXT), '$.id'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.tenant_id'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.card_id'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.player_id'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.chapter_key'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.track_key'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.chapter_title'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.track_title'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.position'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.observed_at'));

-- name: ReadBatterySettings :many
SELECT CAST(json_array(id) AS TEXT) AS cursor, CAST(json_object('id', id, 'tenant_id', tenant_id, 'revision', revision, 'enabled', enabled, 'retention_days', retention_days, 'card_context', card_context) AS TEXT) AS record FROM battery_settings WHERE id >= json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]') AND (CAST(sqlc.arg(first_page) AS INTEGER) = 1 OR id > json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]')) ORDER BY id LIMIT 256;

-- name: ClearBatterySettings :exec
DELETE FROM battery_settings;

-- name: ImportBatterySettings :exec
INSERT INTO battery_settings (id, tenant_id, revision, enabled, retention_days, card_context) VALUES (json_extract(CAST(sqlc.arg(record) AS TEXT), '$.id'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.tenant_id'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.revision'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.enabled'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.retention_days'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.card_context'));

-- name: ReadBatteryLog :many
SELECT CAST(json_array(player_id, session_id, at) AS TEXT) AS cursor, CAST(json_object('tenant_id', tenant_id, 'player_id', player_id, 'session_id', session_id, 'at', at, 'battery', battery, 'charging', charging, 'volume', volume, 'battery_at', battery_at, 'charging_at', charging_at, 'volume_at', volume_at, 'day_mode', day_mode, 'streaming', streaming, 'sleep_timer', sleep_timer, 'headphones', headphones, 'bluetooth', bluetooth, 'nightlight', nightlight, 'day_bright', day_bright, 'night_bright', night_bright, 'dim_timeout', dim_timeout, 'shutdown_timeout', shutdown_timeout, 'conditions_at', conditions_at) AS TEXT) AS record FROM battery_log WHERE (player_id, session_id, at) >= (json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]'), json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[1]'), json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[2]')) AND (CAST(sqlc.arg(first_page) AS INTEGER) = 1 OR (player_id, session_id, at) > (json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]'), json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[1]'), json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[2]'))) ORDER BY player_id, session_id, at LIMIT 256;

-- name: ClearBatteryLog :exec
DELETE FROM battery_log;

-- name: ImportBatteryLog :exec
INSERT INTO battery_log (tenant_id, player_id, session_id, at, battery, charging, volume, battery_at, charging_at, volume_at, day_mode, streaming, sleep_timer, headphones, bluetooth, nightlight, day_bright, night_bright, dim_timeout, shutdown_timeout, conditions_at) VALUES (json_extract(CAST(sqlc.arg(record) AS TEXT), '$.tenant_id'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.player_id'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.session_id'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.at'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.battery'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.charging'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.volume'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.battery_at'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.charging_at'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.volume_at'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.day_mode'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.streaming'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.sleep_timer'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.headphones'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.bluetooth'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.nightlight'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.day_bright'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.night_bright'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.dim_timeout'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.shutdown_timeout'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.conditions_at'));

-- name: ReadBatteryContext :many
SELECT CAST(json_array(player_id, session_id, at) AS TEXT) AS cursor, CAST(json_object('player_id', player_id, 'session_id', session_id, 'at', at, 'card_id', card_id, 'playback', playback, 'card_at', card_at, 'playback_at', playback_at) AS TEXT) AS record FROM battery_context WHERE (player_id, session_id, at) >= (json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]'), json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[1]'), json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[2]')) AND (CAST(sqlc.arg(first_page) AS INTEGER) = 1 OR (player_id, session_id, at) > (json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]'), json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[1]'), json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[2]'))) ORDER BY player_id, session_id, at LIMIT 256;

-- name: ClearBatteryContext :exec
DELETE FROM battery_context;

-- name: ImportBatteryContext :exec
INSERT INTO battery_context (player_id, session_id, at, card_id, playback, card_at, playback_at) VALUES (json_extract(CAST(sqlc.arg(record) AS TEXT), '$.player_id'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.session_id'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.at'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.card_id'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.playback'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.card_at'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.playback_at'));

-- name: ReadCardUsage :many
SELECT CAST(json_array(card_id) AS TEXT) AS cursor, CAST(json_object('card_id', card_id, 'tenant_id', tenant_id, 'played_at', played_at) AS TEXT) AS record FROM card_usage WHERE card_id >= json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]') AND (CAST(sqlc.arg(first_page) AS INTEGER) = 1 OR card_id > json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]')) ORDER BY card_id LIMIT 256;

-- name: ClearCardUsage :exec
DELETE FROM card_usage;

-- name: ImportCardUsage :exec
INSERT INTO card_usage (card_id, tenant_id, played_at) VALUES (json_extract(CAST(sqlc.arg(record) AS TEXT), '$.card_id'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.tenant_id'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.played_at'));

-- name: ReadNotifyChannels :many
SELECT CAST(json_array(id) AS TEXT) AS cursor, CAST(json_object('id', id, 'tenant_id', tenant_id, 'kind', kind, 'name', name, 'enabled', enabled, 'events', events, 'host', host, 'secret', hex(secret), 'revision', revision, 'last_status', last_status, 'last_at', last_at) AS TEXT) AS record FROM notify_channels WHERE id >= json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]') AND (CAST(sqlc.arg(first_page) AS INTEGER) = 1 OR id > json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]')) ORDER BY id LIMIT 256;

-- name: ClearNotifyChannels :exec
DELETE FROM notify_channels;

-- name: ImportNotifyChannels :exec
INSERT INTO notify_channels (id, tenant_id, kind, name, enabled, events, host, secret, revision, last_status, last_at) VALUES (json_extract(CAST(sqlc.arg(record) AS TEXT), '$.id'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.tenant_id'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.kind'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.name'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.enabled'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.events'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.host'), unhex(json_extract(CAST(sqlc.arg(record) AS TEXT), '$.secret')), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.revision'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.last_status'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.last_at'));

-- name: ReadRoutines :many
SELECT CAST(json_array(id) AS TEXT) AS cursor, CAST(json_object('id', id, 'tenant_id', tenant_id, 'name', name, 'enabled', enabled, 'definition', definition, 'revision', revision, 'updated_at', updated_at) AS TEXT) AS record FROM routines WHERE id >= json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]') AND (CAST(sqlc.arg(first_page) AS INTEGER) = 1 OR id > json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]')) ORDER BY id LIMIT 256;

-- name: ClearRoutines :exec
DELETE FROM routines;

-- name: ImportRoutines :exec
INSERT INTO routines (id, tenant_id, name, enabled, definition, revision, updated_at) VALUES (json_extract(CAST(sqlc.arg(record) AS TEXT), '$.id'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.tenant_id'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.name'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.enabled'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.definition'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.revision'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.updated_at'));

-- name: ReadRoutinePlayers :many
SELECT CAST(json_array(routine_id, player_id) AS TEXT) AS cursor, CAST(json_object('routine_id', routine_id, 'player_id', player_id) AS TEXT) AS record FROM routine_players WHERE (routine_id, player_id) >= (json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]'), json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[1]')) AND (CAST(sqlc.arg(first_page) AS INTEGER) = 1 OR (routine_id, player_id) > (json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]'), json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[1]'))) ORDER BY routine_id, player_id LIMIT 256;

-- name: ClearRoutinePlayers :exec
DELETE FROM routine_players;

-- name: ImportRoutinePlayers :exec
INSERT INTO routine_players (routine_id, player_id) VALUES (json_extract(CAST(sqlc.arg(record) AS TEXT), '$.routine_id'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.player_id'));

-- name: ReadRoutineRuns :many
SELECT CAST(json_array(id) AS TEXT) AS cursor, CAST(json_object('id', id, 'tenant_id', tenant_id, 'routine_id', routine_id, 'device_id', device_id, 'scheduled', scheduled, 'slot', slot, 'depth', depth, 'status', status, 'step', step, 'state', state, 'next_wake_at', next_wake_at, 'started_at', started_at, 'ended_at', ended_at, 'detail', detail, 'saved_at', saved_at) AS TEXT) AS record FROM routine_runs WHERE id >= json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]') AND (CAST(sqlc.arg(first_page) AS INTEGER) = 1 OR id > json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]')) ORDER BY id LIMIT 256;

-- name: ClearRoutineRuns :exec
DELETE FROM routine_runs;

-- name: ImportRoutineRuns :exec
INSERT INTO routine_runs (id, tenant_id, routine_id, device_id, scheduled, slot, depth, status, step, state, next_wake_at, started_at, ended_at, detail, saved_at) VALUES (json_extract(CAST(sqlc.arg(record) AS TEXT), '$.id'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.tenant_id'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.routine_id'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.device_id'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.scheduled'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.slot'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.depth'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.status'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.step'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.state'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.next_wake_at'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.started_at'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.ended_at'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.detail'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.saved_at'));

-- name: ReadListenerProfiles :many
SELECT CAST(json_array(id) AS TEXT) AS cursor, CAST(json_object('id', id, 'tenant_id', tenant_id, 'name', name, 'colour', colour, 'revision', revision) AS TEXT) AS record FROM listener_profiles WHERE id >= json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]') AND (CAST(sqlc.arg(first_page) AS INTEGER) = 1 OR id > json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]')) ORDER BY id LIMIT 256;

-- name: ClearListenerProfiles :exec
DELETE FROM listener_profiles;

-- name: ImportListenerProfiles :exec
INSERT INTO listener_profiles (id, tenant_id, name, colour, revision) VALUES (json_extract(CAST(sqlc.arg(record) AS TEXT), '$.id'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.tenant_id'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.name'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.colour'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.revision'));

-- name: ReadListenerPlayers :many
SELECT CAST(json_array(listener_id, player_id) AS TEXT) AS cursor, CAST(json_object('listener_id', listener_id, 'player_id', player_id) AS TEXT) AS record FROM listener_players WHERE (listener_id, player_id) >= (json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]'), json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[1]')) AND (CAST(sqlc.arg(first_page) AS INTEGER) = 1 OR (listener_id, player_id) > (json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]'), json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[1]'))) ORDER BY listener_id, player_id LIMIT 256;

-- name: ClearListenerPlayers :exec
DELETE FROM listener_players;

-- name: ImportListenerPlayers :exec
INSERT INTO listener_players (listener_id, player_id) VALUES (json_extract(CAST(sqlc.arg(record) AS TEXT), '$.listener_id'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.player_id'));

-- name: ReadListenerFavourites :many
SELECT CAST(json_array(listener_id, card_id) AS TEXT) AS cursor, CAST(json_object('listener_id', listener_id, 'card_id', card_id) AS TEXT) AS record FROM listener_favourites WHERE (listener_id, card_id) >= (json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]'), json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[1]')) AND (CAST(sqlc.arg(first_page) AS INTEGER) = 1 OR (listener_id, card_id) > (json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]'), json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[1]'))) ORDER BY listener_id, card_id LIMIT 256;

-- name: ClearListenerFavourites :exec
DELETE FROM listener_favourites;

-- name: ImportListenerFavourites :exec
INSERT INTO listener_favourites (listener_id, card_id) VALUES (json_extract(CAST(sqlc.arg(record) AS TEXT), '$.listener_id'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.card_id'));

-- name: ReadCardRatings :many
SELECT CAST(json_array(card_id) AS TEXT) AS cursor, CAST(json_object('card_id', card_id, 'tenant_id', tenant_id, 'stars', stars, 'revision', revision) AS TEXT) AS record FROM card_ratings WHERE card_id >= json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]') AND (CAST(sqlc.arg(first_page) AS INTEGER) = 1 OR card_id > json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]')) ORDER BY card_id LIMIT 256;

-- name: ClearCardRatings :exec
DELETE FROM card_ratings;

-- name: ImportCardRatings :exec
INSERT INTO card_ratings (card_id, tenant_id, stars, revision) VALUES (json_extract(CAST(sqlc.arg(record) AS TEXT), '$.card_id'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.tenant_id'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.stars'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.revision'));

-- name: ReadHistoryListeners :many
SELECT CAST(json_array(entry_id) AS TEXT) AS cursor, CAST(json_object('entry_id', entry_id, 'tenant_id', tenant_id, 'updated_at', updated_at) AS TEXT) AS record FROM history_listeners WHERE entry_id >= json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]') AND (CAST(sqlc.arg(first_page) AS INTEGER) = 1 OR entry_id > json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]')) ORDER BY entry_id LIMIT 256;

-- name: ClearHistoryListenerRows :exec
DELETE FROM history_listeners;

-- name: ImportHistoryListeners :exec
INSERT INTO history_listeners (entry_id, tenant_id, updated_at) VALUES (json_extract(CAST(sqlc.arg(record) AS TEXT), '$.entry_id'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.tenant_id'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.updated_at'));

-- name: ReadHistoryListenerLinks :many
SELECT CAST(json_array(entry_id, listener_id) AS TEXT) AS cursor, CAST(json_object('entry_id', entry_id, 'listener_id', listener_id) AS TEXT) AS record FROM history_listener_links WHERE (entry_id, listener_id) >= (json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]'), json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[1]')) AND (CAST(sqlc.arg(first_page) AS INTEGER) = 1 OR (entry_id, listener_id) > (json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]'), json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[1]'))) ORDER BY entry_id, listener_id LIMIT 256;

-- name: ClearHistoryListenerLinks :exec
DELETE FROM history_listener_links;

-- name: ImportHistoryListenerLinks :exec
INSERT INTO history_listener_links (entry_id, listener_id) VALUES (json_extract(CAST(sqlc.arg(record) AS TEXT), '$.entry_id'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.listener_id'));

-- name: ReadKeys :many
SELECT CAST(json_array(id) AS TEXT) AS cursor, CAST(json_object('id', id, 'tenant_id', tenant_id, 'name', name, 'secret_hash', secret_hash, 'secret_sealed', secret_sealed, 'all_players', all_players, 'all_cards', all_cards, 'permissions', permissions, 'schedule', schedule, 'paused', paused, 'origins', origins, 'people', people, 'people_ids', people_ids, 'theme', theme, 'preset', preset, 'expires_at', expires_at, 'last_used_ip', last_used_ip, 'created_at', created_at, 'last_used_at', last_used_at, 'revision', revision) AS TEXT) AS record FROM api_keys WHERE id >= json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]') AND (CAST(sqlc.arg(first_page) AS INTEGER) = 1 OR id > json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]')) ORDER BY id LIMIT 256;

-- name: ClearKeys :exec
DELETE FROM api_keys;

-- name: ImportKeys :exec
INSERT INTO api_keys (id, tenant_id, name, secret_hash, secret_sealed, all_players, all_cards, permissions, schedule, paused, origins, people, people_ids, theme, preset, expires_at, last_used_ip, created_at, last_used_at, revision) VALUES (json_extract(CAST(sqlc.arg(record) AS TEXT), '$.id'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.tenant_id'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.name'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.secret_hash'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.secret_sealed'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.all_players'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.all_cards'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.permissions'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.schedule'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.paused'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.origins'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.people'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.people_ids'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.theme'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.preset'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.expires_at'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.last_used_ip'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.created_at'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.last_used_at'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.revision'));

-- name: ReadKeyPlayerRows :many
SELECT CAST(json_array(key_id, player_id) AS TEXT) AS cursor, CAST(json_object('key_id', key_id, 'player_id', player_id) AS TEXT) AS record FROM api_key_players WHERE (key_id, player_id) >= (json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]'), json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[1]')) AND (CAST(sqlc.arg(first_page) AS INTEGER) = 1 OR (key_id, player_id) > (json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]'), json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[1]'))) ORDER BY key_id, player_id LIMIT 256;

-- name: ClearKeyPlayerRows :exec
DELETE FROM api_key_players;

-- name: ImportKeyPlayerRows :exec
INSERT INTO api_key_players (key_id, player_id) VALUES (json_extract(CAST(sqlc.arg(record) AS TEXT), '$.key_id'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.player_id'));

-- name: ReadKeyCardRows :many
SELECT CAST(json_array(key_id, card_id) AS TEXT) AS cursor, CAST(json_object('key_id', key_id, 'card_id', card_id, 'position', position) AS TEXT) AS record FROM api_key_cards WHERE (key_id, card_id) >= (json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]'), json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[1]')) AND (CAST(sqlc.arg(first_page) AS INTEGER) = 1 OR (key_id, card_id) > (json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]'), json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[1]'))) ORDER BY key_id, card_id LIMIT 256;

-- name: ClearKeyCardRows :exec
DELETE FROM api_key_cards;

-- name: ImportKeyCardRows :exec
INSERT INTO api_key_cards (key_id, card_id, position) VALUES (json_extract(CAST(sqlc.arg(record) AS TEXT), '$.key_id'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.card_id'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.position'));

-- name: ReadCommandLogRows :many
SELECT CAST(json_array(id) AS TEXT) AS cursor, CAST(json_object('id', id, 'at', at, 'player_id', player_id, 'player_name', player_name, 'action', action, 'detail', detail, 'source_kind', source_kind, 'source_id', source_id, 'source_name', source_name, 'via', via, 'client_ip', client_ip, 'result', result) AS TEXT) AS record FROM command_log WHERE id >= json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]') AND (CAST(sqlc.arg(first_page) AS INTEGER) = 1 OR id > json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]')) ORDER BY id LIMIT 256;

-- name: ClearCommandLogRows :exec
DELETE FROM command_log;

-- name: ImportCommandLogRows :exec
INSERT INTO command_log (id, at, player_id, player_name, action, detail, source_kind, source_id, source_name, via, client_ip, result) VALUES (json_extract(CAST(sqlc.arg(record) AS TEXT), '$.id'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.at'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.player_id'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.player_name'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.action'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.detail'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.source_kind'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.source_id'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.source_name'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.via'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.client_ip'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.result'));

-- name: ReadHistoryPlaySends :many
SELECT CAST(json_array(id) AS TEXT) AS cursor, CAST(json_object('id', id, 'player_id', player_id, 'card_id', card_id, 'sent_at', sent_at) AS TEXT) AS record
FROM history_play_sends WHERE id >= json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]')
AND (CAST(sqlc.arg(first_page) AS INTEGER) = 1 OR id > json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]'))
ORDER BY id LIMIT 256;

-- name: ClearHistoryPlaySends :exec
DELETE FROM history_play_sends;

-- name: ImportHistoryPlaySends :exec
INSERT INTO history_play_sends (id, player_id, card_id, sent_at)
VALUES (json_extract(CAST(sqlc.arg(record) AS TEXT), '$.id'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.player_id'),
 json_extract(CAST(sqlc.arg(record) AS TEXT), '$.card_id'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.sent_at'));

-- name: ReadListeningDayRows :many
SELECT CAST(json_array(day, player_id, card_id) AS TEXT) AS cursor, CAST(json_object('day', day, 'player_id', player_id, 'card_id', card_id, 'milliseconds', milliseconds, 'chapters', chapters, 'sessions', sessions, 'hours', json(hours)) AS TEXT) AS record FROM listening_days WHERE (day, player_id, card_id) >= (json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]'), json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[1]'), json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[2]')) AND (CAST(sqlc.arg(first_page) AS INTEGER) = 1 OR (day, player_id, card_id) > (json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]'), json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[1]'), json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[2]'))) ORDER BY day, player_id, card_id LIMIT 256;

-- name: ClearListeningDayRows :exec
DELETE FROM listening_days;

-- name: ImportListeningDayRows :exec
INSERT INTO listening_days (day, player_id, card_id, milliseconds, chapters, sessions, hours) VALUES (json_extract(CAST(sqlc.arg(record) AS TEXT), '$.day'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.player_id'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.card_id'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.milliseconds'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.chapters'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.sessions'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.hours'));

-- name: ReadListeningFinishRows :many
SELECT CAST(json_array(scope, card_id, finished_at) AS TEXT) AS cursor, CAST(json_object('scope', scope, 'card_id', card_id, 'finished_at', finished_at, 'row_start', row_start, 'chapters', chapters, 'ticked', json(ticked)) AS TEXT) AS record FROM listening_finishes WHERE (scope, card_id, finished_at) >= (json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]'), json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[1]'), json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[2]')) AND (CAST(sqlc.arg(first_page) AS INTEGER) = 1 OR (scope, card_id, finished_at) > (json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]'), json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[1]'), json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[2]'))) ORDER BY scope, card_id, finished_at LIMIT 256;

-- name: ClearListeningFinishRows :exec
DELETE FROM listening_finishes;

-- name: ImportListeningFinishRows :exec
INSERT INTO listening_finishes (scope, card_id, finished_at, row_start, chapters, ticked) VALUES (json_extract(CAST(sqlc.arg(record) AS TEXT), '$.scope'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.card_id'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.finished_at'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.row_start'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.chapters'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.ticked'));
