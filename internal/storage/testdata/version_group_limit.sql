WITH RECURSIVE numbers(n) AS (SELECT 1 UNION ALL SELECT n+1 FROM numbers WHERE n < 100)
INSERT INTO card_version_members(card_id, work_key)
SELECT CASE WHEN n = 1 THEN 'A' ELSE 'absent-' || n END, 'existing-work' FROM numbers;
