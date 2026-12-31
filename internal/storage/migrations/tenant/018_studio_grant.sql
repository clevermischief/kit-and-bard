


CREATE TABLE yoto_accounts_next (
    id INTEGER PRIMARY KEY CHECK (id IN (1, 2)),
    tenant_id TEXT NOT NULL CHECK (tenant_id = 'default'),
    refresh_cipher BLOB NOT NULL,
    client_id TEXT NOT NULL,
    redirect_uri TEXT NOT NULL,
    access_expires_at INTEGER NOT NULL,
    refresh_in_progress INTEGER NOT NULL CHECK (refresh_in_progress IN (0, 1)),
    status TEXT NOT NULL CHECK (status IN ('not_linked', 'ok', 'needs_sign_in'))
) STRICT;
INSERT INTO yoto_accounts_next SELECT * FROM yoto_accounts;
INSERT INTO yoto_accounts_next VALUES (2, 'default', X'', '', '', 0, 0, 'not_linked');
DROP TABLE yoto_accounts;
ALTER TABLE yoto_accounts_next RENAME TO yoto_accounts;

PRAGMA user_version = 18;
