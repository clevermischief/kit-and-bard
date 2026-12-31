




CREATE TABLE covers (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    design TEXT NOT NULL CHECK (length(design) <= 16384),
    content_type TEXT NOT NULL CHECK (content_type IN ('image/png', 'image/jpeg')),
    image BLOB NOT NULL CHECK (length(image) BETWEEN 1 AND 2097152),
    sent_to TEXT NOT NULL DEFAULT '' CHECK (length(sent_to) <= 512),
    created_at INTEGER NOT NULL CHECK (created_at >= 0)
) STRICT;
CREATE INDEX covers_sent_to ON covers (sent_to) WHERE sent_to != '';

CREATE TABLE cover_pictures (
    sha256 TEXT PRIMARY KEY CHECK (length(sha256) = 64),
    content_type TEXT NOT NULL CHECK (content_type IN ('image/png', 'image/jpeg', 'image/webp')),
    data BLOB NOT NULL CHECK (length(data) BETWEEN 1 AND 4194304),
    used_at INTEGER NOT NULL CHECK (used_at >= 0)
) STRICT;




CREATE TABLE cover_series (
    name_key TEXT PRIMARY KEY CHECK (length(name_key) BETWEEN 1 AND 160),
    look TEXT NOT NULL CHECK (length(look) <= 2048),
    used_at INTEGER NOT NULL CHECK (used_at >= 0)
) STRICT;

PRAGMA user_version = 15;
