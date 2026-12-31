ALTER TABLE library_cards ADD COLUMN hold_after INTEGER NOT NULL DEFAULT 0 CHECK (hold_after >= 0);
PRAGMA user_version = 26;
