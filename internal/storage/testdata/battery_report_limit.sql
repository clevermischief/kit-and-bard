WITH RECURSIVE numbers(n) AS (SELECT 0 UNION ALL SELECT n+1 FROM numbers WHERE n < 50000)
INSERT INTO battery_log(tenant_id,player_id,session_id,at,battery,charging,volume,battery_at,charging_at,volume_at)
SELECT 'default','a','oversized',1800000000000+n,50,NULL,NULL,1800000000000+n,0,0 FROM numbers;
