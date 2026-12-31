


ALTER TABLE jukeboxes ADD COLUMN preset TEXT NOT NULL DEFAULT 'jukebox'
 CHECK(preset IN ('jukebox', 'speaker_bridge', 'automation', 'read_only', 'custom'));
ALTER TABLE jukeboxes ADD COLUMN expires_at INTEGER NOT NULL DEFAULT 0 CHECK(expires_at >= 0);
ALTER TABLE jukeboxes ADD COLUMN last_used_ip TEXT NOT NULL DEFAULT '' CHECK(length(last_used_ip) <= 45);
UPDATE jukeboxes SET controls = json_insert(controls, '$[#]', 'players.read', '$[#]', 'cards.read', '$[#]', 'people.read', '$[#]', 'page.jukebox');


CREATE TABLE command_log (
 id INTEGER PRIMARY KEY,
 at INTEGER NOT NULL CHECK(at > 0),
 player_id TEXT NOT NULL CHECK(length(player_id) <= 128),
 player_name TEXT NOT NULL CHECK(length(player_name) <= 80),
 action TEXT NOT NULL CHECK(length(action) BETWEEN 1 AND 32),
 detail TEXT NOT NULL CHECK(json_valid(detail)),
 source_kind TEXT NOT NULL CHECK(source_kind IN ('key', 'jukebox', 'routine', 'web', 'system')),
 source_id INTEGER NOT NULL CHECK(source_id >= 0),
 source_name TEXT NOT NULL CHECK(length(source_name) <= 80),
 via TEXT NOT NULL CHECK(length(via) <= 40),
 client_ip TEXT NOT NULL CHECK(length(client_ip) <= 45),
 result TEXT NOT NULL CHECK(length(result) BETWEEN 1 AND 64)
) STRICT;
CREATE INDEX command_log_at ON command_log(at);
CREATE INDEX command_log_player ON command_log(player_id, id);
CREATE INDEX command_log_source ON command_log(source_kind, source_id, id);
INSERT INTO command_log (at, player_id, player_name, action, detail, source_kind, source_id, source_name, via, client_ip, result)
 SELECT a.at, a.player_id, '', a.action, CASE WHEN a.card_id = '' THEN '{}' ELSE json_object('card_id', a.card_id) END,
  'jukebox', a.jukebox_id, j.name, 'jukebox', '', a.result
 FROM jukebox_activity AS a JOIN jukeboxes AS j ON j.id = a.jukebox_id ORDER BY a.id;
DROP TABLE jukebox_activity;
PRAGMA user_version = 33;
