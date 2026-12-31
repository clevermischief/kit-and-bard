INSERT OR IGNORE INTO library_state(id, synced_at) VALUES(1, 500);
UPDATE library_state SET synced_at = 500 WHERE id = 1;
INSERT INTO library_cards(card_id, tenant_id, title, cover_url, author, series, description, kind, added_at, changed_at, first_seen)
VALUES ('Added', 'default', 'Story', '', '', '', '', 'official', 90, 150, 100),
       ('Changed', 'default', 'Story', '', '', '', '', 'official', 250, 40, 0),
       ('FirstSeen', 'default', 'Story', '', '', '', '', 'official', 180, NULL, 80),
       ('Legacy', 'default', 'Story', '', '', '', '', 'official', NULL, NULL, 0);
