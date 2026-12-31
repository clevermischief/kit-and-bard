








CREATE TABLE service_report_settings (
    connection_id INTEGER PRIMARY KEY REFERENCES connected_services (id) ON DELETE CASCADE,
    enabled INTEGER NOT NULL CHECK (enabled IN (0, 1)),
    who TEXT NOT NULL CHECK (json_valid(who) AND length(who) <= 8192),
    default_listener TEXT NOT NULL CHECK (length(default_listener) <= 128),
    offline INTEGER NOT NULL CHECK (offline IN (0, 1)),
    updated_at INTEGER NOT NULL CHECK (updated_at >= 0)
) STRICT;

CREATE TABLE listening_reports (
    id TEXT PRIMARY KEY CHECK (length(id) BETWEEN 1 AND 128),
    connection_id INTEGER NOT NULL REFERENCES connected_services (id) ON DELETE CASCADE,
    item_id TEXT NOT NULL CHECK (length(item_id) BETWEEN 1 AND 128),
    body TEXT NOT NULL CHECK (json_valid(body) AND length(body) <= 65536),
    created_at INTEGER NOT NULL CHECK (created_at >= 0),
    next_at INTEGER NOT NULL CHECK (next_at >= 0),
    attempts INTEGER NOT NULL CHECK (attempts >= 0)
) STRICT;

CREATE INDEX listening_reports_next ON listening_reports (next_at, id);

PRAGMA user_version = 12;
