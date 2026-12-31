-- Yoto OAuth application overrides saved in Settings.
-- Foundation-owned table mirrored in combined tenant schema for cutover parity.
CREATE TABLE oauth_settings (
    id INTEGER PRIMARY KEY CHECK (id = 1),
    players_mode TEXT NOT NULL DEFAULT 'inherit' CHECK (players_mode IN ('inherit', 'default', 'custom')),
    players_client_id TEXT NOT NULL DEFAULT '' CHECK (length(players_client_id) <= 128),
    studio_mode TEXT NOT NULL DEFAULT 'inherit' CHECK (studio_mode IN ('inherit', 'default', 'custom')),
    studio_client_id TEXT NOT NULL DEFAULT '' CHECK (length(studio_client_id) <= 128),
    redirect_uri TEXT NOT NULL DEFAULT '' CHECK (length(redirect_uri) <= 512)
) STRICT;

INSERT INTO oauth_settings (id, players_mode, players_client_id, studio_mode, studio_client_id, redirect_uri)
VALUES (1, 'inherit', '', 'inherit', '', '');

PRAGMA user_version = 39;
