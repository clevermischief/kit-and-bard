






CREATE TABLE connected_services (
    id INTEGER PRIMARY KEY,
    name TEXT NOT NULL CHECK (length(name) BETWEEN 1 AND 60),
    host TEXT NOT NULL CHECK (length(host) BETWEEN 1 AND 255),
    features TEXT NOT NULL CHECK (json_valid(features) AND length(features) <= 1024),
    secret BLOB NOT NULL CHECK (length(secret) <= 4096),
    last_status TEXT NOT NULL CHECK (length(last_status) <= 40),
    last_at INTEGER NOT NULL CHECK (last_at >= 0),
    last_ok_at INTEGER NOT NULL CHECK (last_ok_at >= 0),
    created_at INTEGER NOT NULL CHECK (created_at >= 0)
) STRICT;

PRAGMA user_version = 9;
