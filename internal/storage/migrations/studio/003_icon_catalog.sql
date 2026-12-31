



CREATE TABLE icon_catalog (
    source TEXT NOT NULL CHECK (source IN ('yoto', 'uploads')),
    media_id TEXT NOT NULL CHECK (length(media_id) BETWEEN 1 AND 128),
    title TEXT NOT NULL CHECK (length(title) <= 800), -- '' for an uploaded icon, which has none
    created_at INTEGER NOT NULL CHECK (created_at >= 0), -- 0 when Yoto gave no time
    PRIMARY KEY (source, media_id)
) STRICT;

CREATE TABLE icon_catalog_reads (
    source TEXT PRIMARY KEY CHECK (source IN ('yoto', 'uploads')),
    read_at INTEGER NOT NULL CHECK (read_at >= 0)
) STRICT;

PRAGMA user_version = 3;
