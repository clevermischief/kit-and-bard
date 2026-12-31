

ALTER TABLE jukeboxes ADD COLUMN secret_sealed TEXT NOT NULL DEFAULT '';
PRAGMA user_version = 29;
