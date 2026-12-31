ALTER TABLE listening_history ADD COLUMN playback_source TEXT NOT NULL DEFAULT '' CHECK(playback_source IN ('','physical','kit_and_bard','yoto_inferred','remote_unknown'));
ALTER TABLE listening_history ADD COLUMN source_started_at INTEGER NOT NULL DEFAULT 0;
ALTER TABLE listening_history ADD COLUMN insertion_observed_at INTEGER NOT NULL DEFAULT 0;
ALTER TABLE listening_history ADD COLUMN paused_at INTEGER NOT NULL DEFAULT 0;
ALTER TABLE listening_history ADD COLUMN resumed_at INTEGER NOT NULL DEFAULT 0;
ALTER TABLE listening_history ADD COLUMN play_send_id TEXT NOT NULL DEFAULT '';
CREATE INDEX history_play_send ON listening_history(play_send_id) WHERE play_send_id <> '';

CREATE TABLE history_play_sends (
 id TEXT PRIMARY KEY,
 player_id TEXT NOT NULL,
 card_id TEXT NOT NULL,
 sent_at INTEGER NOT NULL CHECK(sent_at > 0)
) STRICT;
CREATE INDEX history_play_send_time ON history_play_sends(sent_at, id);
PRAGMA user_version = 27;
