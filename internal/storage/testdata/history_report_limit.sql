WITH RECURSIVE sequence(n) AS (
  SELECT 1 UNION ALL SELECT n + 1 FROM sequence WHERE n < 100001
)
INSERT INTO listening_history
(id, tenant_id, player_id, card_id, chapter_key, track_key, chapter_title, track_title, started_at, ended_at)
SELECT 'report-limit-' || n, 'default', 'a', 'CardA', '', '', '', '', 1000, 2000 FROM sequence;
