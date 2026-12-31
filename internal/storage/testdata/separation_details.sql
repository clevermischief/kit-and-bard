INSERT INTO card_photos(card_id,tenant_id,photo_key,preferred,jpeg) VALUES ('CardA','default','aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa',1,X'00FF01');
INSERT INTO card_details(card_id, version, body) VALUES
('CardA', 2000, '{"card":{"id":"CardA","title":"Story <&>","kind":"official","played_at":333333,"unknown":"discard-private-field"},"chapters":[{"key":"c","title":"Chapter","tracks":[{"key":"t","title":"Track"}]}],"contents_available":true,"metadata":[],"revision":"detail-one","unknown":"discard-private-body"}'),
('CardB', -1, '{"card":{"id":"CardB","title":"Other version","kind":"myo","played_at":444444},"chapters":[],"contents_available":false,"metadata":[],"revision":"detail-two"}');

UPDATE yoto_accounts SET refresh_in_progress=1, status='ok', access_expires_at=1800000000;
UPDATE players SET history_revision=9007199254740991 WHERE device_id='visible';
INSERT INTO users(id,tenant_id,name,role,password_hash) VALUES (-9223372036854775808,'default','retained member','member','retained-password-hash');

WITH RECURSIVE n(x) AS (VALUES(1) UNION ALL SELECT x+1 FROM n WHERE x < 513)
INSERT INTO listening_history(id,tenant_id,player_id,card_id,chapter_key,track_key,chapter_title,track_title,started_at,ended_at)
SELECT printf('history-%04d',x),'default','visible','CardA','c','t','Chapter','Track',1000+x,2000+x FROM n;

WITH RECURSIVE n(x) AS (VALUES(1) UNION ALL SELECT x+1 FROM n WHERE x < 257)
INSERT INTO battery_log(tenant_id,player_id,session_id,at,battery,charging,volume,battery_at,charging_at,volume_at,nightlight,day_bright,conditions_at)
SELECT 'default','visible','copy-session',1799999000000+x,50,0,20,1799999000000+x,1799999000000+x,1799999000000+x,1,40,1799999000000+x FROM n;

INSERT INTO notify_channels(id,tenant_id,kind,name,enabled,events,host,secret,revision,last_status,last_at)
VALUES (7,'default','ntfy','Family',1,'["battery_evening"]','ntfy.example.test',X'00FF10AB7F',3,'sent',1800000000000);

INSERT INTO routines(id,tenant_id,name,enabled,definition,revision,updated_at)
VALUES (4,'default','Bedtime',1,'{"days":"1111111","times":["19:30"],"steps":[{"type":"stop"}]}',2,1800000000000);
INSERT INTO routine_players(routine_id,player_id) VALUES (4,'visible');
INSERT INTO listener_profiles(id,tenant_id,name,colour,revision) VALUES (3,'default','Ada','orange',2);
INSERT INTO listener_players(listener_id,player_id) VALUES (3,'visible');
INSERT INTO listener_favourites(listener_id,card_id) VALUES (3,'CardA');
INSERT INTO card_ratings(card_id,tenant_id,stars,revision) VALUES ('CardZ','default',4,1);
INSERT INTO routine_runs(id,tenant_id,routine_id,device_id,scheduled,slot,depth,status,step,state,next_wake_at,started_at,ended_at,detail,saved_at)
VALUES (9,'default',4,'visible',1,'2026-10-30 19:30',0,'running',0,'{"routine_id":4,"status":"running"}',1800000060000,1800000000000,NULL,'',1800000001000);
INSERT INTO history_listeners(entry_id,tenant_id,updated_at) VALUES ('history-0001','default',5000),('history-0002','default',5000);
INSERT INTO history_listener_links(entry_id,listener_id) VALUES ('history-0001',3);
INSERT INTO api_keys(id,tenant_id,name,secret_hash,all_players,all_cards,permissions,schedule,paused,origins,created_at,last_used_at,revision)
VALUES (5,'default','Kitchen','aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa',0,0,'["play"]','[]',0,'[]',5000,0,1);
INSERT INTO api_key_players(key_id,player_id) VALUES (5,'visible');
INSERT INTO api_key_cards(key_id,card_id,position) VALUES (5,'CardA',0),(5,'CardZ',1);
INSERT INTO command_log(id,at,player_id,player_name,action,detail,source_kind,source_id,source_name,via,client_ip,result) VALUES (1,6000,'visible','','play','{"card_id":"CardA"}','jukebox',5,'Kitchen','jukebox','','sent');
