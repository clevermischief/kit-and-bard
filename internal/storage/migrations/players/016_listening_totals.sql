

CREATE TABLE listening_days (
 day TEXT NOT NULL CHECK (length(day) = 10),
 player_id TEXT NOT NULL CHECK (length(player_id) BETWEEN 1 AND 128),
 card_id TEXT NOT NULL,
 milliseconds INTEGER NOT NULL CHECK (milliseconds >= 0),
 chapters INTEGER NOT NULL CHECK (chapters >= 0),
 sessions INTEGER NOT NULL CHECK (sessions >= 0),
 hours TEXT NOT NULL CHECK (json_valid(hours)),
 PRIMARY KEY (day, player_id, card_id)
) STRICT, WITHOUT ROWID;

CREATE TABLE listening_finishes (
 scope TEXT NOT NULL CHECK (length(scope) <= 128),
 card_id TEXT NOT NULL,
 finished_at INTEGER NOT NULL CHECK (finished_at > 0),
 row_start INTEGER NOT NULL CHECK (row_start > 0),
 chapters INTEGER NOT NULL CHECK (chapters > 0),
 ticked TEXT NOT NULL CHECK (json_valid(ticked)),
 PRIMARY KEY (scope, card_id, finished_at)
) STRICT, WITHOUT ROWID;

CREATE INDEX history_card_time ON listening_history(card_id, started_at);
PRAGMA user_version = 16;
