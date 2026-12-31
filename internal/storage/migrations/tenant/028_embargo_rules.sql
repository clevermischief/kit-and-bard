ALTER TABLE library_state ADD COLUMN embargo_scope TEXT NOT NULL DEFAULT 'official';
ALTER TABLE library_state ADD COLUMN embargo_release TEXT NOT NULL DEFAULT 'play';
ALTER TABLE library_state ADD COLUMN embargo_days INTEGER NOT NULL DEFAULT 7;
-- -1 holds through playback, 0 lifts on playback, positive values are UTC milliseconds.
ALTER TABLE library_cards ADD COLUMN embargo_at INTEGER NOT NULL DEFAULT 0;
PRAGMA user_version = 28;
