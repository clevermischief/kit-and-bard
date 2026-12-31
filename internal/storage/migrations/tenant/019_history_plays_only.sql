

DELETE FROM listening_history WHERE kind = 'gap';
ALTER TABLE listening_history DROP COLUMN gap_open;
ALTER TABLE listening_history DROP COLUMN kind;
PRAGMA user_version = 19;
