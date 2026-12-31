CREATE TABLE player_collection (
    id INTEGER PRIMARY KEY CHECK (id = 1),
    tenant_id TEXT NOT NULL CHECK (tenant_id = 'default'),
    revision INTEGER NOT NULL CHECK (revision >= 0)
) STRICT;
INSERT INTO player_collection VALUES (1, 'default', 0);

CREATE TABLE players (
    device_id TEXT PRIMARY KEY CHECK (length(device_id) BETWEEN 1 AND 128),
    tenant_id TEXT NOT NULL CHECK (tenant_id = 'default'),
    name TEXT NOT NULL CHECK (length(name) <= 512),
    product_type TEXT NOT NULL CHECK (length(product_type) <= 512),
    alias TEXT NOT NULL DEFAULT '' CHECK (length(alias) <= 80),
    sort_order INTEGER NOT NULL CHECK (sort_order >= 0),
    hidden INTEGER NOT NULL DEFAULT 0 CHECK (hidden IN (0, 1)),
    active INTEGER NOT NULL CHECK (active IN (0, 1)),
    last_card_id TEXT NOT NULL CHECK (length(last_card_id) <= 512),
    battery INTEGER CHECK (battery BETWEEN 0 AND 100),
    charging INTEGER CHECK (charging IN (0, 1)),
    volume INTEGER CHECK (volume BETWEEN 0 AND 100),
    observed_at INTEGER NOT NULL CHECK (observed_at BETWEEN 0 AND 8640000000000000)
) STRICT;
PRAGMA user_version = 3;
