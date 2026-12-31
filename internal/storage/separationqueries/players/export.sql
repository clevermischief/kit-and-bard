-- Pin the WAL snapshot before reading any section, including an empty one.
-- name: ExportSnapshotAnchor :one
SELECT revision FROM player_collection WHERE id = 1 AND tenant_id = 'default';

-- name: ExportPlayerPreferences :many
SELECT CAST(substr(json_object(
  'player_id', p.device_id, 'name', p.name, 'product_type', p.product_type,
  'alias', p.alias, 'sort_order', p.sort_order, 'shell_colour', p.shell_colour,
  'history_paused', json(CASE WHEN p.history_paused = 1 THEN 'true' ELSE 'false' END)), 1, 32769) AS TEXT) AS record
 FROM players p WHERE p.tenant_id = 'default' AND p.active = 1 AND p.hidden = 0 AND p.device_id > sqlc.arg(after_key) ORDER BY p.device_id LIMIT 256;

-- name: ExportRememberSettings :many
SELECT CAST(json_object('card_id',json_extract(c.value,'$.card_id'),'title',json_extract(c.value,'$.title'),
 'remember_position',json(CASE WHEN COALESCE(b.enabled,0)=1 THEN 'true' ELSE 'false' END)) AS TEXT) AS record
FROM json_each(CAST(sqlc.arg(cards) AS TEXT)) c
LEFT JOIN bookmark_settings b ON b.card_id=json_extract(c.value,'$.card_id')
ORDER BY json_extract(c.value,'$.card_id');

-- name: ExportHistory :many
SELECT CAST(substr(json_object('id', h.id, 'player_id', p.device_id, 'player_name', COALESCE(NULLIF(p.alias, ''), p.name),
  'product_type', p.product_type, 'card_id', h.card_id,
  'card_title', COALESCE(t.title, ''), 'chapter_key', h.chapter_key, 'track_key', h.track_key,
  'chapter_title', h.chapter_title, 'track_title', h.track_title,
  'started_at', h.started_at, 'ended_at', h.ended_at), 1, 32769) AS TEXT) AS record
 FROM listening_history h JOIN players p ON p.device_id = h.player_id AND p.hidden = 0 AND p.active = 1 AND p.tenant_id = 'default'
 LEFT JOIN card_titles t ON t.card_id = h.card_id
 WHERE h.tenant_id = 'default' AND h.id > sqlc.arg(after_key) ORDER BY h.id LIMIT 256;

-- name: ExportBookmarks :many
SELECT CAST(substr(json_object('id', b.id, 'card_id', b.card_id, 'card_title', '',
  'player_id', p.device_id, 'player_name', COALESCE(NULLIF(p.alias, ''), p.name), 'product_type', p.product_type,
  'chapter_key', b.chapter_key, 'track_key', b.track_key, 'chapter_title', b.chapter_title,
  'track_title', b.track_title, 'position', b.position, 'observed_at', b.observed_at), 1, 32769) AS TEXT) AS record
 FROM bookmark_points b JOIN players p ON p.device_id = b.player_id AND p.hidden = 0 AND p.active = 1 AND p.tenant_id = 'default'
 JOIN bookmark_settings s ON s.card_id = b.card_id AND s.enabled = 1
 WHERE b.tenant_id = 'default' AND b.id > sqlc.arg(after_key) ORDER BY b.id LIMIT 256;

-- Battery card/playback context is deliberately not exported.
-- name: ExportBatteryRows :many
SELECT CAST(json_object('id', printf('%020d', b.at) || ':' || hex(b.player_id) || ':' || hex(b.session_id),
 'player_id',b.player_id,'player_name',COALESCE(NULLIF(p.alias,''),p.name),'session_id',b.session_id,
 'at',b.at,'battery',b.battery,'charging',CASE WHEN b.charging IS NULL THEN NULL ELSE json(CASE WHEN b.charging = 1 THEN 'true' ELSE 'false' END) END,
 'volume',b.volume,'battery_at',b.battery_at,'charging_at',b.charging_at,'volume_at',b.volume_at) AS TEXT) AS record
FROM battery_log b JOIN players p ON p.device_id = b.player_id AND p.active = 1 AND p.hidden = 0 AND p.tenant_id = 'default'
WHERE b.at >= CAST(sqlc.arg(now) AS INTEGER) - (SELECT retention_days * 86400000 FROM battery_settings WHERE id = 1)
AND (printf('%020d', b.at) || ':' || hex(b.player_id) || ':' || hex(b.session_id)) > CAST(sqlc.arg(after_key) AS TEXT) ORDER BY printf('%020d', b.at) || ':' || hex(b.player_id) || ':' || hex(b.session_id) LIMIT 256;

-- name: ExportSetting :one
SELECT value FROM settings WHERE tenant_id = 'default' AND key = ?;

-- Listener profiles with their visible players and favourite cards. The id is the
-- zero-padded row id, so it pages in text order.
-- name: ExportListeners :many
SELECT CAST(substr(json_object('id', printf('%019d', l.id), 'name', l.name, 'colour', l.colour,
  'players', json((SELECT json_group_array(device_id) FROM (SELECT lp.player_id AS device_id FROM listener_players lp
    JOIN players p ON p.device_id = lp.player_id AND p.active = 1 AND p.hidden = 0 AND p.tenant_id = 'default'
    WHERE lp.listener_id = l.id ORDER BY lp.player_id))),
  'favourites', json((SELECT json_group_array(card_id) FROM (SELECT f.card_id AS card_id FROM listener_favourites f
    WHERE f.listener_id = l.id ORDER BY f.card_id)))), 1, 32769) AS TEXT) AS record
 FROM listener_profiles l WHERE l.tenant_id = 'default' AND printf('%019d', l.id) > CAST(sqlc.arg(after_key) AS TEXT) ORDER BY l.id LIMIT 256;

-- name: ExportCardRatings :many
SELECT CAST(json_object('card_id', card_id, 'stars', stars) AS TEXT) AS record
 FROM card_ratings WHERE tenant_id = 'default' AND stars > 0 AND card_id > sqlc.arg(after_key) ORDER BY card_id LIMIT 256;

-- name: ExportKeys :many
-- API keys, api_keys among them, without their secret, hash, use times or
-- addresses; an imported key needs a new secret. `permissions` holds the key's permissions. Hidden and inactive players are left out, as in every section.
SELECT CAST(json_object('id', printf('%019d', j.id), 'name', j.name, 'all_players', json(CASE j.all_players WHEN 1 THEN 'true' ELSE 'false' END),
  'players', json((SELECT json_group_array(device_id) FROM (SELECT jp.player_id AS device_id FROM api_key_players jp
    JOIN players p ON p.device_id = jp.player_id AND p.active = 1 AND p.hidden = 0 AND p.tenant_id = 'default'
    WHERE jp.key_id = j.id ORDER BY jp.player_id))),
  'all_cards', json(CASE j.all_cards WHEN 1 THEN 'true' ELSE 'false' END),
  'cards', json((SELECT json_group_array(card_id) FROM (SELECT c.card_id AS card_id FROM api_key_cards c
    WHERE c.key_id = j.id ORDER BY c.position, c.card_id))),
  'permissions', json(j.permissions), 'schedule', json(j.schedule), 'paused', json(CASE j.paused WHEN 1 THEN 'true' ELSE 'false' END),
  'origins', json(j.origins), 'people', j.people, 'people_ids', json(j.people_ids), 'theme', j.theme,
  'preset', j.preset, 'expires_at', j.expires_at) AS TEXT) AS record
 FROM api_keys j WHERE j.tenant_id = 'default' AND printf('%019d', j.id) > CAST(sqlc.arg(after_key) AS TEXT) ORDER BY j.id LIMIT 256;

-- name: ExportListeningDays :many
-- Daily totals of visible players.
SELECT CAST(json_object('id', d.day || '|' || d.player_id || '|' || d.card_id, 'day', d.day, 'player_id', d.player_id, 'card_id', d.card_id,
  'milliseconds', d.milliseconds, 'chapters', d.chapters, 'sessions', d.sessions, 'hours', json(d.hours)) AS TEXT) AS record
 FROM listening_days d JOIN players p ON p.device_id = d.player_id AND p.hidden = 0 AND p.active = 1 AND p.tenant_id = 'default'
 WHERE d.day || '|' || d.player_id || '|' || d.card_id > sqlc.arg(after_key) ORDER BY d.day || '|' || d.player_id || '|' || d.card_id LIMIT 256;

-- name: ExportListeningFinishes :many
-- Finished cards for everyone (empty player) and for each visible player.
SELECT CAST(json_object('id', f.scope || '|' || f.card_id || '|' || f.finished_at, 'player_id', f.scope, 'card_id', f.card_id,
  'finished_at', f.finished_at, 'chapters', f.chapters) AS TEXT) AS record
 FROM listening_finishes f LEFT JOIN players p ON p.device_id = f.scope AND p.hidden = 0 AND p.active = 1 AND p.tenant_id = 'default'
 WHERE (f.scope = '' OR p.device_id IS NOT NULL) AND f.scope || '|' || f.card_id || '|' || f.finished_at > sqlc.arg(after_key) ORDER BY f.scope || '|' || f.card_id || '|' || f.finished_at LIMIT 256;
