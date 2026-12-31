-- name: ReadUsers :many
SELECT CAST(json_array(id) AS TEXT) AS cursor, CAST(json_object('id', id, 'tenant_id', tenant_id, 'name', name, 'role', role, 'password_hash', password_hash) AS TEXT) AS record FROM users WHERE id >= json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]') AND (CAST(sqlc.arg(first_page) AS INTEGER) = 1 OR id > json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]')) ORDER BY id LIMIT 256;

-- name: ReadSessions :many
SELECT CAST(json_array(id_sha256) AS TEXT) AS cursor, CAST(json_object('id_sha256', id_sha256, 'tenant_id', tenant_id, 'user_id', user_id, 'created_at', created_at, 'expires_at', expires_at) AS TEXT) AS record FROM sessions WHERE id_sha256 >= json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]') AND (CAST(sqlc.arg(first_page) AS INTEGER) = 1 OR id_sha256 > json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]')) ORDER BY id_sha256 LIMIT 256;

-- name: ReadCheckinSettings :many
SELECT CAST(json_array(id) AS TEXT) AS cursor, CAST(json_object('id', id, 'enabled', enabled, 'install_id', install_id, 'last_sent_at', last_sent_at, 'last_status', last_status, 'last_payload_json', last_payload_json) AS TEXT) AS record FROM checkin_settings WHERE id >= json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]') AND (CAST(sqlc.arg(first_page) AS INTEGER) = 1 OR id > json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]')) ORDER BY id LIMIT 256;

-- name: ReadOAuthSettings :many
SELECT CAST(json_array(id) AS TEXT) AS cursor, CAST(json_object('id', id, 'players_mode', players_mode, 'players_client_id', players_client_id, 'studio_mode', studio_mode, 'studio_client_id', studio_client_id, 'redirect_uri', redirect_uri) AS TEXT) AS record FROM oauth_settings WHERE id >= json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]') AND (CAST(sqlc.arg(first_page) AS INTEGER) = 1 OR id > json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]')) ORDER BY id LIMIT 256;

-- name: ReadYotoAccounts :many
SELECT CAST(json_array(id) AS TEXT) AS cursor, CAST(json_object('id', id, 'tenant_id', tenant_id, 'refresh_cipher', hex(refresh_cipher), 'client_id', client_id, 'redirect_uri', redirect_uri, 'access_expires_at', access_expires_at, 'refresh_in_progress', refresh_in_progress, 'status', status) AS TEXT) AS record FROM yoto_accounts WHERE id >= json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]') AND (CAST(sqlc.arg(first_page) AS INTEGER) = 1 OR id > json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]')) ORDER BY id LIMIT 256;

-- name: ReadCardPhotos :many
SELECT CAST(json_array(card_id) AS TEXT) AS cursor,
    CAST(json_object('card_id',card_id,'tenant_id',tenant_id,'photo_key',photo_key,'preferred',preferred,'jpeg',hex(jpeg)) AS TEXT) AS record
FROM card_photos WHERE card_id >= json_extract(CAST(sqlc.arg(after_key) AS TEXT),'$[0]')
AND (CAST(sqlc.arg(first_page) AS INTEGER) = 1 OR card_id > json_extract(CAST(sqlc.arg(after_key) AS TEXT),'$[0]'))
ORDER BY card_id LIMIT 4;

-- name: ReadLibraryCards :many
SELECT CAST(json_array(card_id) AS TEXT) AS cursor, CAST(json_object('card_id', card_id, 'tenant_id', tenant_id, 'title', title, 'cover_url', cover_url, 'author', author, 'series', series, 'description', description, 'kind', kind, 'duration', duration, 'added_at', added_at, 'earliest_added_at', earliest_added_at, 'changed_at', changed_at, 'current_member', current_member, 'first_seen', first_seen, 'seen_after', seen_after, 'gift_released', gift_released, 'hold_after', hold_after, 'embargo_at', embargo_at) AS TEXT) AS record FROM library_cards WHERE card_id >= json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]') AND (CAST(sqlc.arg(first_page) AS INTEGER) = 1 OR card_id > json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]')) ORDER BY card_id LIMIT 256;

-- name: ReadLibraryState :many
SELECT CAST(json_array(id) AS TEXT) AS cursor, CAST(json_object('id', id, 'synced_at', synced_at, 'quarantine_disabled', quarantine_disabled, 'embargo_scope', embargo_scope, 'embargo_release', embargo_release, 'embargo_days', embargo_days) AS TEXT) AS record FROM library_state WHERE id >= json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]') AND (CAST(sqlc.arg(first_page) AS INTEGER) = 1 OR id > json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]')) ORDER BY id LIMIT 256;

-- name: ReadCardDetails :many
SELECT CAST(json_array(card_id) AS TEXT) AS cursor, CAST(json_object('card_id', card_id, 'version', version, 'body', body) AS TEXT) AS record FROM card_details WHERE card_id >= json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]') AND (CAST(sqlc.arg(first_page) AS INTEGER) = 1 OR card_id > json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]')) ORDER BY card_id LIMIT 1;

-- name: ReadCardAnnotations :many
SELECT CAST(json_array(card_id) AS TEXT) AS cursor, CAST(json_object('card_id', card_id, 'tenant_id', tenant_id, 'pinned', pinned, 'notes', notes, 'revision', revision, 'visibility', visibility) AS TEXT) AS record FROM card_annotations WHERE card_id >= json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]') AND (CAST(sqlc.arg(first_page) AS INTEGER) = 1 OR card_id > json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]')) ORDER BY card_id LIMIT 256;

-- name: ReadCardRelationshipState :many
SELECT CAST(json_array(id) AS TEXT) AS cursor, CAST(json_object('id', id, 'revision', revision) AS TEXT) AS record FROM card_relationship_state WHERE id >= json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]') AND (CAST(sqlc.arg(first_page) AS INTEGER) = 1 OR id > json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]')) ORDER BY id LIMIT 256;

-- name: ReadCardVersionMembers :many
SELECT CAST(json_array(card_id) AS TEXT) AS cursor, CAST(json_object('card_id', card_id, 'work_key', work_key) AS TEXT) AS record FROM card_version_members WHERE card_id >= json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]') AND (CAST(sqlc.arg(first_page) AS INTEGER) = 1 OR card_id > json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]')) ORDER BY card_id LIMIT 256;

-- name: ReadCardSeriesSettings :many
SELECT CAST(json_array(card_id) AS TEXT) AS cursor, CAST(json_object('card_id', card_id, 'mode', mode, 'title', title, 'position', position) AS TEXT) AS record FROM card_series_settings WHERE card_id >= json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]') AND (CAST(sqlc.arg(first_page) AS INTEGER) = 1 OR card_id > json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]')) ORDER BY card_id LIMIT 256;

-- name: ReadSettings :many
SELECT CAST(json_array(tenant_id, key) AS TEXT) AS cursor, CAST(json_object('tenant_id', tenant_id, 'key', key, 'value', value) AS TEXT) AS record FROM settings WHERE (tenant_id, key) >= (json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]'), json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[1]')) AND (CAST(sqlc.arg(first_page) AS INTEGER) = 1 OR (tenant_id, key) > (json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]'), json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[1]'))) AND key IN ('history.retention_days', 'diagnostics', 'stream_limits', 'stream_plays', 'notifications', 'listening', 'listening.state') ORDER BY tenant_id, key LIMIT 256;

-- name: ReadPlayerCollection :many
SELECT CAST(json_array(id) AS TEXT) AS cursor, CAST(json_object('id', id, 'tenant_id', tenant_id, 'revision', revision) AS TEXT) AS record FROM player_collection WHERE id >= json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]') AND (CAST(sqlc.arg(first_page) AS INTEGER) = 1 OR id > json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]')) ORDER BY id LIMIT 256;

-- name: ReadPlayers :many
SELECT CAST(json_array(device_id) AS TEXT) AS cursor, CAST(json_object('device_id', device_id, 'tenant_id', tenant_id, 'name', name, 'product_type', product_type, 'alias', alias, 'sort_order', sort_order, 'hidden', hidden, 'active', active, 'last_card_id', last_card_id, 'battery', battery, 'charging', charging, 'volume', volume, 'observed_at', observed_at, 'last_card_version_yoto', last_card_version_yoto, 'shell_colour', shell_colour, 'history_paused', history_paused, 'history_revision', history_revision) AS TEXT) AS record FROM players WHERE device_id >= json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]') AND (CAST(sqlc.arg(first_page) AS INTEGER) = 1 OR device_id > json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]')) ORDER BY device_id LIMIT 256;

-- name: ReadCardTitles :many
SELECT CAST(json_array(card_id) AS TEXT) AS cursor, CAST(json_object('card_id', card_id, 'tenant_id', tenant_id, 'title', title, 'version_yoto', version_yoto, 'fetched_at', fetched_at) AS TEXT) AS record FROM card_titles WHERE card_id >= json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]') AND (CAST(sqlc.arg(first_page) AS INTEGER) = 1 OR card_id > json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]')) ORDER BY card_id LIMIT 256;

-- name: ReadListeningHistory :many
SELECT CAST(json_array(id) AS TEXT) AS cursor, CAST(json_object('id', id, 'tenant_id', tenant_id, 'player_id', player_id, 'card_id', card_id, 'chapter_key', chapter_key, 'track_key', track_key, 'chapter_title', chapter_title, 'track_title', track_title, 'started_at', started_at, 'ended_at', ended_at, 'playback_source', playback_source, 'source_started_at', source_started_at, 'insertion_observed_at', insertion_observed_at, 'paused_at', paused_at, 'resumed_at', resumed_at, 'play_send_id', play_send_id, 'book_place', book_place) AS TEXT) AS record FROM listening_history WHERE id >= json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]') AND (CAST(sqlc.arg(first_page) AS INTEGER) = 1 OR id > json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]')) ORDER BY id LIMIT 256;

-- name: ReadBookmarkSettings :many
SELECT CAST(json_array(card_id) AS TEXT) AS cursor, CAST(json_object('card_id', card_id, 'tenant_id', tenant_id, 'enabled', enabled, 'revision', revision, 'enabled_at', enabled_at) AS TEXT) AS record FROM bookmark_settings WHERE card_id >= json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]') AND (CAST(sqlc.arg(first_page) AS INTEGER) = 1 OR card_id > json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]')) ORDER BY card_id LIMIT 256;

-- name: ReadBookmarkPoints :many
SELECT CAST(json_array(id) AS TEXT) AS cursor, CAST(json_object('id', id, 'tenant_id', tenant_id, 'card_id', card_id, 'player_id', player_id, 'chapter_key', chapter_key, 'track_key', track_key, 'chapter_title', chapter_title, 'track_title', track_title, 'position', position, 'observed_at', observed_at) AS TEXT) AS record FROM bookmark_points WHERE id >= json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]') AND (CAST(sqlc.arg(first_page) AS INTEGER) = 1 OR id > json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]')) ORDER BY id LIMIT 256;

-- name: ReadBatterySettings :many
SELECT CAST(json_array(id) AS TEXT) AS cursor, CAST(json_object('id', id, 'tenant_id', tenant_id, 'revision', revision, 'enabled', enabled, 'retention_days', retention_days, 'card_context', card_context) AS TEXT) AS record FROM battery_settings WHERE id >= json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]') AND (CAST(sqlc.arg(first_page) AS INTEGER) = 1 OR id > json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]')) ORDER BY id LIMIT 256;

-- name: ReadBatteryLog :many
SELECT CAST(json_array(player_id, session_id, at) AS TEXT) AS cursor, CAST(json_object('tenant_id', tenant_id, 'player_id', player_id, 'session_id', session_id, 'at', at, 'battery', battery, 'charging', charging, 'volume', volume, 'battery_at', battery_at, 'charging_at', charging_at, 'volume_at', volume_at, 'day_mode', day_mode, 'streaming', streaming, 'sleep_timer', sleep_timer, 'headphones', headphones, 'bluetooth', bluetooth, 'nightlight', nightlight, 'day_bright', day_bright, 'night_bright', night_bright, 'dim_timeout', dim_timeout, 'shutdown_timeout', shutdown_timeout, 'conditions_at', conditions_at) AS TEXT) AS record FROM battery_log WHERE (player_id, session_id, at) >= (json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]'), json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[1]'), json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[2]')) AND (CAST(sqlc.arg(first_page) AS INTEGER) = 1 OR (player_id, session_id, at) > (json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]'), json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[1]'), json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[2]'))) ORDER BY player_id, session_id, at LIMIT 256;

-- name: ReadBatteryContext :many
SELECT CAST(json_array(player_id, session_id, at) AS TEXT) AS cursor, CAST(json_object('player_id', player_id, 'session_id', session_id, 'at', at, 'card_id', card_id, 'playback', playback, 'card_at', card_at, 'playback_at', playback_at) AS TEXT) AS record FROM battery_context WHERE (player_id, session_id, at) >= (json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]'), json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[1]'), json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[2]')) AND (CAST(sqlc.arg(first_page) AS INTEGER) = 1 OR (player_id, session_id, at) > (json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]'), json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[1]'), json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[2]'))) ORDER BY player_id, session_id, at LIMIT 256;

-- name: ReadCardUsage :many
SELECT CAST(json_array(card_id) AS TEXT) AS cursor, CAST(json_object('card_id', card_id, 'tenant_id', tenant_id, 'played_at', played_at) AS TEXT) AS record FROM library_cards WHERE card_id >= json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]') AND (CAST(sqlc.arg(first_page) AS INTEGER) = 1 OR card_id > json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]')) AND played_at IS NOT NULL ORDER BY card_id LIMIT 256;

-- name: ReadNotifyChannels :many
SELECT CAST(json_array(id) AS TEXT) AS cursor, CAST(json_object('id', id, 'tenant_id', tenant_id, 'kind', kind, 'name', name, 'enabled', enabled, 'events', events, 'host', host, 'secret', hex(secret), 'revision', revision, 'last_status', last_status, 'last_at', last_at) AS TEXT) AS record FROM notify_channels WHERE id >= json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]') AND (CAST(sqlc.arg(first_page) AS INTEGER) = 1 OR id > json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]')) ORDER BY id LIMIT 256;

-- name: ReadRoutines :many
SELECT CAST(json_array(id) AS TEXT) AS cursor, CAST(json_object('id', id, 'tenant_id', tenant_id, 'name', name, 'enabled', enabled, 'definition', definition, 'revision', revision, 'updated_at', updated_at) AS TEXT) AS record FROM routines WHERE id >= json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]') AND (CAST(sqlc.arg(first_page) AS INTEGER) = 1 OR id > json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]')) ORDER BY id LIMIT 256;

-- name: ReadRoutinePlayers :many
SELECT CAST(json_array(routine_id, player_id) AS TEXT) AS cursor, CAST(json_object('routine_id', routine_id, 'player_id', player_id) AS TEXT) AS record FROM routine_players WHERE (routine_id, player_id) >= (json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]'), json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[1]')) AND (CAST(sqlc.arg(first_page) AS INTEGER) = 1 OR (routine_id, player_id) > (json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]'), json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[1]'))) ORDER BY routine_id, player_id LIMIT 256;

-- name: ReadRoutineRuns :many
SELECT CAST(json_array(id) AS TEXT) AS cursor, CAST(json_object('id', id, 'tenant_id', tenant_id, 'routine_id', routine_id, 'device_id', device_id, 'scheduled', scheduled, 'slot', slot, 'depth', depth, 'status', status, 'step', step, 'state', state, 'next_wake_at', next_wake_at, 'started_at', started_at, 'ended_at', ended_at, 'detail', detail, 'saved_at', saved_at) AS TEXT) AS record FROM routine_runs WHERE id >= json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]') AND (CAST(sqlc.arg(first_page) AS INTEGER) = 1 OR id > json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]')) ORDER BY id LIMIT 256;

-- name: UnknownSettingsCount :one
SELECT count(*) FROM settings WHERE key NOT IN ('history.retention_days', 'diagnostics', 'stream_limits', 'stream_plays', 'notifications', 'listening', 'listening.state');

-- name: ReadListenerProfiles :many
SELECT CAST(json_array(id) AS TEXT) AS cursor, CAST(json_object('id', id, 'tenant_id', tenant_id, 'name', name, 'colour', colour, 'revision', revision) AS TEXT) AS record FROM listener_profiles WHERE id >= json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]') AND (CAST(sqlc.arg(first_page) AS INTEGER) = 1 OR id > json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]')) ORDER BY id LIMIT 256;

-- name: ReadListenerPlayers :many
SELECT CAST(json_array(listener_id, player_id) AS TEXT) AS cursor, CAST(json_object('listener_id', listener_id, 'player_id', player_id) AS TEXT) AS record FROM listener_players WHERE (listener_id, player_id) >= (json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]'), json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[1]')) AND (CAST(sqlc.arg(first_page) AS INTEGER) = 1 OR (listener_id, player_id) > (json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]'), json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[1]'))) ORDER BY listener_id, player_id LIMIT 256;

-- name: ReadListenerFavourites :many
SELECT CAST(json_array(listener_id, card_id) AS TEXT) AS cursor, CAST(json_object('listener_id', listener_id, 'card_id', card_id) AS TEXT) AS record FROM listener_favourites WHERE (listener_id, card_id) >= (json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]'), json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[1]')) AND (CAST(sqlc.arg(first_page) AS INTEGER) = 1 OR (listener_id, card_id) > (json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]'), json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[1]'))) ORDER BY listener_id, card_id LIMIT 256;

-- name: ReadCardRatings :many
SELECT CAST(json_array(card_id) AS TEXT) AS cursor, CAST(json_object('card_id', card_id, 'tenant_id', tenant_id, 'stars', stars, 'revision', revision) AS TEXT) AS record FROM card_ratings WHERE card_id >= json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]') AND (CAST(sqlc.arg(first_page) AS INTEGER) = 1 OR card_id > json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]')) ORDER BY card_id LIMIT 256;

-- name: ReadHistoryListeners :many
SELECT CAST(json_array(entry_id) AS TEXT) AS cursor, CAST(json_object('entry_id', entry_id, 'tenant_id', tenant_id, 'updated_at', updated_at) AS TEXT) AS record FROM history_listeners WHERE entry_id >= json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]') AND (CAST(sqlc.arg(first_page) AS INTEGER) = 1 OR entry_id > json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]')) ORDER BY entry_id LIMIT 256;

-- name: ReadHistoryListenerLinks :many
SELECT CAST(json_array(entry_id, listener_id) AS TEXT) AS cursor, CAST(json_object('entry_id', entry_id, 'listener_id', listener_id) AS TEXT) AS record FROM history_listener_links WHERE (entry_id, listener_id) >= (json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]'), json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[1]')) AND (CAST(sqlc.arg(first_page) AS INTEGER) = 1 OR (entry_id, listener_id) > (json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]'), json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[1]'))) ORDER BY entry_id, listener_id LIMIT 256;

-- name: ReadKeys :many
SELECT CAST(json_array(id) AS TEXT) AS cursor, CAST(json_object('id', id, 'tenant_id', tenant_id, 'name', name, 'secret_hash', secret_hash, 'secret_sealed', secret_sealed, 'all_players', all_players, 'all_cards', all_cards, 'permissions', permissions, 'schedule', schedule, 'paused', paused, 'origins', origins, 'people', people, 'people_ids', people_ids, 'theme', theme, 'preset', preset, 'expires_at', expires_at, 'last_used_ip', last_used_ip, 'created_at', created_at, 'last_used_at', last_used_at, 'revision', revision) AS TEXT) AS record FROM api_keys WHERE id >= json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]') AND (CAST(sqlc.arg(first_page) AS INTEGER) = 1 OR id > json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]')) ORDER BY id LIMIT 256;

-- name: ReadKeyPlayerRows :many
SELECT CAST(json_array(key_id, player_id) AS TEXT) AS cursor, CAST(json_object('key_id', key_id, 'player_id', player_id) AS TEXT) AS record FROM api_key_players WHERE (key_id, player_id) >= (json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]'), json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[1]')) AND (CAST(sqlc.arg(first_page) AS INTEGER) = 1 OR (key_id, player_id) > (json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]'), json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[1]'))) ORDER BY key_id, player_id LIMIT 256;

-- name: ReadKeyCardRows :many
SELECT CAST(json_array(key_id, card_id) AS TEXT) AS cursor, CAST(json_object('key_id', key_id, 'card_id', card_id, 'position', position) AS TEXT) AS record FROM api_key_cards WHERE (key_id, card_id) >= (json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]'), json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[1]')) AND (CAST(sqlc.arg(first_page) AS INTEGER) = 1 OR (key_id, card_id) > (json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]'), json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[1]'))) ORDER BY key_id, card_id LIMIT 256;

-- name: ReadCommandLogRows :many
SELECT CAST(json_array(id) AS TEXT) AS cursor, CAST(json_object('id', id, 'at', at, 'player_id', player_id, 'player_name', player_name, 'action', action, 'detail', detail, 'source_kind', source_kind, 'source_id', source_id, 'source_name', source_name, 'via', via, 'client_ip', client_ip, 'result', result) AS TEXT) AS record FROM command_log WHERE id >= json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]') AND (CAST(sqlc.arg(first_page) AS INTEGER) = 1 OR id > json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]')) ORDER BY id LIMIT 256;

-- name: ReadHistoryPlaySends :many
SELECT CAST(json_array(id) AS TEXT) AS cursor, CAST(json_object('id', id, 'player_id', player_id, 'card_id', card_id, 'sent_at', sent_at) AS TEXT) AS record
FROM history_play_sends WHERE id >= json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]')
AND (CAST(sqlc.arg(first_page) AS INTEGER) = 1 OR id > json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]'))
ORDER BY id LIMIT 256;

-- name: ReadListeningDayRows :many
SELECT CAST(json_array(day, player_id, card_id) AS TEXT) AS cursor, CAST(json_object('day', day, 'player_id', player_id, 'card_id', card_id, 'milliseconds', milliseconds, 'chapters', chapters, 'sessions', sessions, 'hours', json(hours)) AS TEXT) AS record FROM listening_days WHERE (day, player_id, card_id) >= (json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]'), json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[1]'), json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[2]')) AND (CAST(sqlc.arg(first_page) AS INTEGER) = 1 OR (day, player_id, card_id) > (json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]'), json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[1]'), json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[2]'))) ORDER BY day, player_id, card_id LIMIT 256;

-- name: ReadListeningFinishRows :many
SELECT CAST(json_array(scope, card_id, finished_at) AS TEXT) AS cursor, CAST(json_object('scope', scope, 'card_id', card_id, 'finished_at', finished_at, 'row_start', row_start, 'chapters', chapters, 'ticked', json(ticked)) AS TEXT) AS record FROM listening_finishes WHERE (scope, card_id, finished_at) >= (json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]'), json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[1]'), json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[2]')) AND (CAST(sqlc.arg(first_page) AS INTEGER) = 1 OR (scope, card_id, finished_at) > (json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]'), json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[1]'), json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[2]'))) ORDER BY scope, card_id, finished_at LIMIT 256;
