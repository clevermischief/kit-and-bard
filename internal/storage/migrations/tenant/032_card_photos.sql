CREATE TABLE card_photos (
    card_id TEXT PRIMARY KEY REFERENCES library_cards(card_id) ON DELETE CASCADE,
    tenant_id TEXT NOT NULL DEFAULT 'default',
    photo_key TEXT NOT NULL UNIQUE CHECK(length(photo_key) = 64),
    preferred INTEGER NOT NULL CHECK(preferred IN (0, 1)),
    jpeg BLOB NOT NULL CHECK(length(jpeg) BETWEEN 1 AND 262144)
);
PRAGMA user_version = 32;
