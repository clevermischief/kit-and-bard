

ALTER TABLE listening_history ADD COLUMN book_place TEXT NOT NULL DEFAULT '' CHECK (book_place = '' OR (json_valid(book_place) AND length(book_place) <= 4096));
PRAGMA user_version = 37;
