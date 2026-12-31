INSERT INTO listening_history(id, tenant_id, player_id, kind, card_id, chapter_key, track_key, chapter_title, track_title, started_at, ended_at, gap_open)
VALUES ('old', 'default', 'a', 'play', 'CardA', '', '', '', '', 1000, 2000, 0),
('gap', 'default', 'a', 'gap', '', '', '', '', '', 2000, 3000, 1);
