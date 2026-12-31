ALTER TABLE players ADD COLUMN history_paused INTEGER NOT NULL DEFAULT 0 CHECK (history_paused IN (0, 1));
ALTER TABLE players ADD COLUMN history_revision INTEGER NOT NULL DEFAULT 0 CHECK (history_revision >= 0);
PRAGMA user_version = 13;
