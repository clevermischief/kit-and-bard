

CREATE TABLE notify_channels_next (
 id INTEGER PRIMARY KEY,
 tenant_id TEXT NOT NULL CHECK(tenant_id = 'default'),
 kind TEXT NOT NULL CHECK(kind IN ('ntfy','webhook','apprise','webpush')),
 name TEXT NOT NULL CHECK(length(name) BETWEEN 1 AND 60),
 enabled INTEGER NOT NULL CHECK(enabled IN (0,1)),
 events TEXT NOT NULL CHECK(json_valid(events)),
 host TEXT NOT NULL CHECK(length(host) <= 255),
 secret BLOB NOT NULL,
 revision INTEGER NOT NULL CHECK(revision BETWEEN 1 AND 9007199254740991),
 last_status TEXT NOT NULL CHECK(length(last_status) <= 40),
 last_at INTEGER NOT NULL CHECK(last_at >= 0)
) STRICT;
INSERT INTO notify_channels_next (id, tenant_id, kind, name, enabled, events, host, secret, revision, last_status, last_at)
SELECT id, tenant_id, kind, name, enabled, events, host, secret, revision, last_status, last_at FROM notify_channels;
DROP TABLE notify_channels;
ALTER TABLE notify_channels_next RENAME TO notify_channels;
PRAGMA user_version = 20;
