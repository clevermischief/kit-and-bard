-- Sanitized metadata only: never raw upstream card bodies or audio URLs.
ALTER TABLE library_cards ADD COLUMN current_member INTEGER NOT NULL DEFAULT 1 CHECK(current_member IN (0, 1));
CREATE TABLE card_details (
    card_id TEXT PRIMARY KEY REFERENCES library_cards(card_id) ON DELETE CASCADE,
    version INTEGER NOT NULL,
    body TEXT NOT NULL CHECK (length(body) <= 2097152)
) STRICT;
PRAGMA user_version = 8;
