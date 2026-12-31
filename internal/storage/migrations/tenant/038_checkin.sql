

CREATE TABLE checkin_settings (
    id INTEGER PRIMARY KEY CHECK (id = 1),
    enabled INTEGER NOT NULL DEFAULT 0 CHECK (enabled IN (0, 1)),
    install_id TEXT NOT NULL DEFAULT '' CHECK (length(install_id) <= 64),
    last_sent_at INTEGER NOT NULL DEFAULT 0 CHECK (last_sent_at >= 0),
    last_status TEXT NOT NULL DEFAULT '' CHECK (length(last_status) <= 32),
    last_payload_json TEXT NOT NULL DEFAULT '' CHECK (length(last_payload_json) <= 2048)
) STRICT;

INSERT INTO checkin_settings (id, enabled, install_id, last_sent_at, last_status, last_payload_json)
VALUES (1, 0, '', 0, '', '');

PRAGMA user_version = 38;
