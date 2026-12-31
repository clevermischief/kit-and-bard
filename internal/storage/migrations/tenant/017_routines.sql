
CREATE TABLE routines (
 id INTEGER PRIMARY KEY,
 tenant_id TEXT NOT NULL CHECK(tenant_id = 'default'),
 name TEXT NOT NULL CHECK(length(name) BETWEEN 1 AND 60),
 enabled INTEGER NOT NULL CHECK(enabled IN (0,1)),
 definition TEXT NOT NULL CHECK(json_valid(definition)),
 revision INTEGER NOT NULL CHECK(revision BETWEEN 1 AND 9007199254740991),
 updated_at INTEGER NOT NULL CHECK(updated_at >= 0)
) STRICT;
CREATE TABLE routine_players (
 routine_id INTEGER NOT NULL REFERENCES routines(id) ON DELETE CASCADE,
 player_id TEXT NOT NULL CHECK(length(player_id) BETWEEN 1 AND 128),
 PRIMARY KEY (routine_id, player_id)
) STRICT, WITHOUT ROWID;
CREATE INDEX routine_players_player ON routine_players(player_id);

CREATE TABLE routine_runs (
 id INTEGER PRIMARY KEY,
 tenant_id TEXT NOT NULL CHECK(tenant_id = 'default'),
 routine_id INTEGER NOT NULL CHECK(routine_id > 0),
 device_id TEXT NOT NULL CHECK(length(device_id) BETWEEN 1 AND 128),
 scheduled INTEGER NOT NULL CHECK(scheduled IN (0,1)),
 slot TEXT CHECK(slot IS NULL OR length(slot) = 16),
 depth INTEGER NOT NULL CHECK(depth BETWEEN 0 AND 5),
 status TEXT NOT NULL CHECK(status IN ('waiting','running','done','yielded','cancelled','superseded','skipped','interrupted','failed')),
 step INTEGER NOT NULL CHECK(step >= -1),
 state TEXT NOT NULL CHECK(json_valid(state)),
 next_wake_at INTEGER CHECK(next_wake_at IS NULL OR next_wake_at >= 0),
 started_at INTEGER NOT NULL CHECK(started_at >= 0),
 ended_at INTEGER CHECK(ended_at IS NULL OR ended_at >= started_at),
 detail TEXT NOT NULL CHECK(length(detail) <= 40),
 saved_at INTEGER NOT NULL CHECK(saved_at >= 0)
) STRICT;

CREATE UNIQUE INDEX routine_runs_slot ON routine_runs(routine_id, device_id, slot) WHERE slot IS NOT NULL;
CREATE UNIQUE INDEX routine_runs_active ON routine_runs(device_id) WHERE status IN ('waiting','running');
CREATE INDEX routine_runs_player ON routine_runs(device_id, started_at DESC, id DESC);
CREATE INDEX routine_runs_ended ON routine_runs(ended_at) WHERE ended_at IS NOT NULL;
PRAGMA user_version = 17;
