CREATE TABLE settings (
    tenant_id TEXT NOT NULL CHECK (tenant_id = 'default'),
    key TEXT NOT NULL CHECK (length(key) > 0),
    value TEXT NOT NULL CHECK (json_valid(value)),
    PRIMARY KEY (tenant_id, key)
) STRICT;

PRAGMA user_version = 1;
