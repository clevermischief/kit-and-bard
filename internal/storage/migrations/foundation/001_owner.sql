-- Prepared owner schema; normal runtime does not open this layout yet.

CREATE TABLE users (
    id INTEGER PRIMARY KEY,
    tenant_id TEXT NOT NULL CHECK (tenant_id = 'default'),
    name TEXT NOT NULL UNIQUE,
    role TEXT NOT NULL CHECK (role IN ('admin', 'member')),
    password_hash TEXT NOT NULL
) STRICT;

CREATE TABLE sessions (
    id_sha256 TEXT PRIMARY KEY,
    tenant_id TEXT NOT NULL CHECK (tenant_id = 'default'),
    user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    created_at INTEGER NOT NULL,
    expires_at INTEGER NOT NULL
) STRICT;

CREATE INDEX sessions_expiry ON sessions(expires_at);

PRAGMA user_version = 1;
