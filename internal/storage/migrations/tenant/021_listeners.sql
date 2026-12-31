

CREATE TABLE listener_profiles (
 id INTEGER PRIMARY KEY,
 tenant_id TEXT NOT NULL CHECK(tenant_id = 'default'),
 name TEXT NOT NULL CHECK(length(name) BETWEEN 1 AND 40),
 colour TEXT NOT NULL CHECK(colour IN ('','sage','blue','orange','purple','pink','red','green','yellow','white','charcoal')),
 revision INTEGER NOT NULL CHECK(revision BETWEEN 1 AND 9007199254740991)
) STRICT;
CREATE TABLE listener_players (
 listener_id INTEGER NOT NULL REFERENCES listener_profiles(id) ON DELETE CASCADE,
 player_id TEXT NOT NULL CHECK(length(player_id) BETWEEN 1 AND 128),
 PRIMARY KEY (listener_id, player_id)
) STRICT, WITHOUT ROWID;

CREATE TABLE listener_favourites (
 listener_id INTEGER NOT NULL REFERENCES listener_profiles(id) ON DELETE CASCADE,
 card_id TEXT NOT NULL CHECK(length(card_id) BETWEEN 1 AND 32),
 PRIMARY KEY (listener_id, card_id)
) STRICT, WITHOUT ROWID;
CREATE INDEX listener_favourites_card ON listener_favourites(card_id);


CREATE TABLE card_ratings (
 card_id TEXT PRIMARY KEY CHECK(length(card_id) BETWEEN 1 AND 32),
 tenant_id TEXT NOT NULL CHECK(tenant_id = 'default'),
 stars INTEGER NOT NULL CHECK(stars BETWEEN 0 AND 5),
 revision INTEGER NOT NULL CHECK(revision BETWEEN 1 AND 9007199254740991)
) STRICT;
PRAGMA user_version = 21;
