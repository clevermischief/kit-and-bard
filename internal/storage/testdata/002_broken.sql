CREATE TABLE should_rollback (id INTEGER);
PRAGMA user_version = 2;
INSERT INTO missing_table VALUES (1);
