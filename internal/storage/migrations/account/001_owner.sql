-- Prepared owner schema; normal runtime does not open this layout yet.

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

PRAGMA user_version = 1;
