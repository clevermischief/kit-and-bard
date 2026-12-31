INSERT INTO card_titles(card_id,tenant_id,title,version_yoto,fetched_at) VALUES
('CardA','default','Stale cached title','v1',1000),
('CachedOnly','default','Fallback card title','v1',1000);

INSERT INTO listening_history(id,tenant_id,player_id,card_id,chapter_key,track_key,chapter_title,track_title,started_at,ended_at)
VALUES ('cached-fallback','default','visible','CachedOnly','c','t','Chapter','Track',2700,2800);

UPDATE battery_context SET card_id='CardA' WHERE player_id='visible';
