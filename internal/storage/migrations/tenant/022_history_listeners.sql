


CREATE TABLE history_listeners (
 entry_id TEXT PRIMARY KEY REFERENCES listening_history(id) ON DELETE CASCADE,
 tenant_id TEXT NOT NULL CHECK(tenant_id = 'default'),
 updated_at INTEGER NOT NULL CHECK(updated_at > 0)
) STRICT;
CREATE TABLE history_listener_links (
 entry_id TEXT NOT NULL REFERENCES history_listeners(entry_id) ON DELETE CASCADE,
 listener_id INTEGER NOT NULL REFERENCES listener_profiles(id) ON DELETE CASCADE,
 PRIMARY KEY (entry_id, listener_id)
) STRICT, WITHOUT ROWID;
CREATE INDEX history_listener_links_listener ON history_listener_links(listener_id);
PRAGMA user_version = 22;
