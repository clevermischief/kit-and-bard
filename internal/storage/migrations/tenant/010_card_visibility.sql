ALTER TABLE card_annotations ADD COLUMN visibility TEXT NOT NULL DEFAULT 'library'
 CHECK (visibility IN ('library','archived'));
PRAGMA user_version = 10;
