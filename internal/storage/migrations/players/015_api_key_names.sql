


ALTER TABLE jukeboxes RENAME TO api_keys;
ALTER TABLE api_keys RENAME COLUMN controls TO permissions;
ALTER TABLE jukebox_players RENAME TO api_key_players;
ALTER TABLE api_key_players RENAME COLUMN jukebox_id TO key_id;
ALTER TABLE jukebox_cards RENAME TO api_key_cards;
ALTER TABLE api_key_cards RENAME COLUMN jukebox_id TO key_id;
PRAGMA user_version = 15;
