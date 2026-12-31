


CREATE TABLE jukeboxes (
 id INTEGER PRIMARY KEY,
 tenant_id TEXT NOT NULL CHECK(tenant_id = 'default'),
 name TEXT NOT NULL CHECK(length(name) BETWEEN 1 AND 40),
 secret_hash TEXT NOT NULL UNIQUE CHECK(length(secret_hash) = 64),
 all_players INTEGER NOT NULL CHECK(all_players IN (0, 1)),
 all_cards INTEGER NOT NULL CHECK(all_cards IN (0, 1)),
 controls TEXT NOT NULL CHECK(json_valid(controls)),
 schedule TEXT NOT NULL CHECK(json_valid(schedule)),
 paused INTEGER NOT NULL CHECK(paused IN (0, 1)),
 origins TEXT NOT NULL CHECK(json_valid(origins)),
 created_at INTEGER NOT NULL CHECK(created_at > 0),
 last_used_at INTEGER NOT NULL CHECK(last_used_at >= 0),
 revision INTEGER NOT NULL CHECK(revision BETWEEN 1 AND 9007199254740991)
) STRICT;
CREATE TABLE jukebox_players (
 jukebox_id INTEGER NOT NULL REFERENCES jukeboxes(id) ON DELETE CASCADE,
 player_id TEXT NOT NULL CHECK(length(player_id) BETWEEN 1 AND 128),
 PRIMARY KEY (jukebox_id, player_id)
) STRICT, WITHOUT ROWID;
CREATE TABLE jukebox_cards (
 jukebox_id INTEGER NOT NULL REFERENCES jukeboxes(id) ON DELETE CASCADE,
 card_id TEXT NOT NULL CHECK(length(card_id) BETWEEN 1 AND 32),
 position INTEGER NOT NULL CHECK(position >= 0),
 PRIMARY KEY (jukebox_id, card_id)
) STRICT, WITHOUT ROWID;

CREATE TABLE jukebox_activity (
 id INTEGER PRIMARY KEY,
 jukebox_id INTEGER NOT NULL REFERENCES jukeboxes(id) ON DELETE CASCADE,
 at INTEGER NOT NULL CHECK(at > 0),
 player_id TEXT NOT NULL CHECK(length(player_id) <= 128),
 action TEXT NOT NULL CHECK(length(action) BETWEEN 1 AND 32),
 card_id TEXT NOT NULL CHECK(length(card_id) <= 32),
 result TEXT NOT NULL CHECK(length(result) BETWEEN 1 AND 64)
) STRICT;
CREATE INDEX jukebox_activity_jukebox ON jukebox_activity(jukebox_id, id);
PRAGMA user_version = 24;
