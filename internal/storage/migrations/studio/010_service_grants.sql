




ALTER TABLE connected_services ADD COLUMN grants TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(grants) AND length(grants) <= 1024);
ALTER TABLE connected_services ADD COLUMN reports INTEGER NOT NULL DEFAULT 0 CHECK (reports IN (0, 1));

PRAGMA user_version = 10;
