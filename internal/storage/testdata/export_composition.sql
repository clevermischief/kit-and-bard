-- A complete first page of enabled bookmarks outside the current library.
INSERT INTO bookmark_settings(card_id,tenant_id,enabled,revision,enabled_at)
VALUES ('Removed','default',1,1,1);
WITH RECURSIVE n(x) AS (VALUES(1) UNION ALL SELECT x+1 FROM n WHERE x < 256)
INSERT INTO bookmark_points(id,tenant_id,card_id,player_id,chapter_key,track_key,chapter_title,track_title,position,observed_at)
SELECT printf('a-point-%04d',x),'default','Removed','visible','c','t','Removed chapter','Track',25,2000+x FROM n;

-- Enough current cards for Remember to cross multiple page boundaries.
WITH RECURSIVE n(x) AS (VALUES(1) UNION ALL SELECT x+1 FROM n WHERE x < 513)
INSERT INTO library_cards(card_id,tenant_id,title,cover_url,author,series,description,kind,duration,added_at,changed_at,played_at)
SELECT printf('Extra%04d',x),'default','Extra card','','','','','official',NULL,NULL,NULL,NULL FROM n;
INSERT INTO library_cards(card_id,tenant_id,title,cover_url,author,series,description,kind,current_member)
VALUES ('Removed','default','Retained library title','','','','','official',0);
INSERT INTO card_titles(card_id,tenant_id,title,version_yoto,fetched_at)
VALUES ('Removed','default','Older Players title','',1000), ('Absent','default','Players fallback','',1000);
INSERT INTO listening_history(id,tenant_id,player_id,card_id,chapter_key,track_key,chapter_title,track_title,started_at,ended_at)
VALUES ('retained-history','default','visible','Removed','c','t','','',1000,2000),
('fallback-history','default','visible','Absent','c','t','','',1000,2000);
