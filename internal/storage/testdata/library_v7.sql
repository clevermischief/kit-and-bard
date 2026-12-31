INSERT INTO library_cards (card_id, tenant_id, title, cover_url, author, series, description, kind, duration, added_at, changed_at, played_at)
VALUES ('CardA', 'default', 'Invented story', 'https://cdn.yoto.io/art', '', '', '', 'myo', 0, NULL, 1, NULL);
UPDATE library_state SET synced_at = 1800000000000 WHERE id = 1;
