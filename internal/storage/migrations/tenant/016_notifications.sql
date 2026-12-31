

CREATE TABLE notify_channels (
 id INTEGER PRIMARY KEY,
 tenant_id TEXT NOT NULL CHECK(tenant_id = 'default'),
 kind TEXT NOT NULL CHECK(kind IN ('ntfy','webhook','apprise')),
 name TEXT NOT NULL CHECK(length(name) BETWEEN 1 AND 60),
 enabled INTEGER NOT NULL CHECK(enabled IN (0,1)),
 events TEXT NOT NULL CHECK(json_valid(events)),
 host TEXT NOT NULL CHECK(length(host) <= 255),
 secret BLOB NOT NULL,
 revision INTEGER NOT NULL CHECK(revision BETWEEN 1 AND 9007199254740991),
 last_status TEXT NOT NULL CHECK(length(last_status) <= 40),
 last_at INTEGER NOT NULL CHECK(last_at >= 0)
) STRICT;
PRAGMA user_version = 16;
