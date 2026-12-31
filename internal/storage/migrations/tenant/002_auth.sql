CREATE TABLE yoto_accounts (
    id INTEGER PRIMARY KEY CHECK (id = 1),
    tenant_id TEXT NOT NULL CHECK (tenant_id = 'default'),
    refresh_cipher BLOB NOT NULL,
    client_id TEXT NOT NULL,
    redirect_uri TEXT NOT NULL,
    access_expires_at INTEGER NOT NULL,
    refresh_in_progress INTEGER NOT NULL CHECK (refresh_in_progress IN (0, 1)),
    status TEXT NOT NULL CHECK (status IN ('not_linked', 'ok', 'needs_sign_in'))
) STRICT;
INSERT INTO yoto_accounts VALUES (1, 'default', X'', '', '', 0, 0, 'not_linked');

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
PRAGMA user_version = 2;
