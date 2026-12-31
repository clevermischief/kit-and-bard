

ALTER TABLE jukeboxes ADD COLUMN people TEXT NOT NULL DEFAULT 'linked';
ALTER TABLE jukeboxes ADD COLUMN people_ids TEXT NOT NULL DEFAULT '[]';
ALTER TABLE jukeboxes ADD COLUMN theme TEXT NOT NULL DEFAULT 'system';
PRAGMA user_version = 12;
