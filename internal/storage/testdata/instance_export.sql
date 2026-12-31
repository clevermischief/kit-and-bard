INSERT INTO players(device_id, tenant_id, name, product_type, alias, sort_order, hidden, active, last_card_id, battery, charging, volume, observed_at)
VALUES ('visible','default','Visible player','mini','Bedside',0,0,1,'private-last-card',50,0,4,1000),
('hidden-private','default','Hidden-private-name','v3','',1,1,1,'hidden-private-card',50,0,4,1000),
('inactive-private','default','Inactive-private-name','v3','',2,0,0,'inactive-private-card',50,0,4,1000);
INSERT INTO library_cards(card_id,tenant_id,title,cover_url,author,series,description,kind,duration,added_at,changed_at,played_at)
VALUES ('CardA','default','Story <&>','https://example.test/art?token=provider-private','Author','Series','provider-private-body','official',100,1000,2000,333333),
('CardB','default','Other version','','Author','Series','','myo',NULL,NULL,NULL,NULL);
INSERT INTO card_annotations(card_id,tenant_id,pinned,notes,revision,visibility) VALUES
('CardA','default',1,'A note <&> "quote"',1,'archived'), ('Removed','default',1,'removed-private-note',1,'library');
INSERT INTO bookmark_settings(card_id,tenant_id,enabled,revision,enabled_at) VALUES ('CardA','default',1,1,1), ('CardB','default',0,1,1);
INSERT INTO bookmark_points(id,tenant_id,card_id,player_id,chapter_key,track_key,chapter_title,track_title,position,observed_at) VALUES
('visible-point','default','CardA','visible','c','t','Chapter','Track',25,2000),
('hidden-private-point','default','CardA','hidden-private','c','t','hidden-private-title','Track',30,3000),
('inactive-private-point','default','CardA','inactive-private','c','t','inactive-private-title','Track',30,3000),
('disabled-private-point','default','CardB','visible','c','t','disabled-private-title','Track',30,3000);
INSERT INTO listening_history(id,tenant_id,player_id,card_id,chapter_key,track_key,chapter_title,track_title,started_at,ended_at) VALUES
('visible-history','default','visible','CardA','c','t','Chapter','Track',1000,2000),
('hidden-private-history','default','hidden-private','hidden-private-card','c','t','hidden-private-title','',1000,2000),
('inactive-private-history','default','inactive-private','inactive-private-card','c','t','inactive-private-title','',1000,2000);
INSERT INTO card_version_members(card_id,work_key) VALUES ('CardA','group-one'),('CardB','group-one');
INSERT INTO card_series_settings(card_id,mode,title,position) VALUES ('CardA','local','Household series',2);
INSERT INTO settings(tenant_id,key,value) VALUES
('default','history.retention_days','30'),
('default','diagnostics','{"enabled":true,"interval_minutes":15,"resolvers":["1.1.1.1"],"notices":false,"quiet_start":0,"quiet_end":0,"unknown":"setting-private-secret"}'),
('default','unknown-secret','"setting-private-secret"');
UPDATE yoto_accounts SET client_id='account-private-secret',redirect_uri='https://example.test/private',refresh_cipher=X'1111';
INSERT INTO users(id,tenant_id,name,role,password_hash) VALUES (1,'default','account-private-name','admin','password-private-secret');
INSERT INTO sessions(id_sha256,tenant_id,user_id,created_at,expires_at) VALUES ('session-private-secret','default',1,1000,2000);

INSERT INTO battery_log(tenant_id,player_id,session_id,at,battery,charging,volume,battery_at,charging_at,volume_at) VALUES
('default','visible','export-session',1799999999000,0,0,NULL,1799999999000,1799999999000,0),
('default','hidden-private','export-session',1799999999000,50,1,20,1799999999000,1799999999000,1799999999000);
UPDATE battery_settings SET card_context = 1 WHERE id = 1;
INSERT INTO battery_context(player_id,session_id,at,card_id,playback,card_at,playback_at)
VALUES ('visible','export-session',1799999999000,'battery-private-context','playing',1799999999000,1799999999000);

INSERT INTO listener_profiles(id,tenant_id,name,colour,revision) VALUES (2,'default','Ada','orange',1),(10,'default','Bo','',1);
INSERT INTO listener_players(listener_id,player_id) VALUES (2,'visible'),(2,'hidden-private');
INSERT INTO listener_favourites(listener_id,card_id) VALUES (2,'CardB'),(2,'CardA');
INSERT INTO card_ratings(card_id,tenant_id,stars,revision) VALUES ('CardA','default',5,1),('CardB','default',0,2);
INSERT INTO api_keys(id,tenant_id,name,secret_hash,all_players,all_cards,permissions,schedule,paused,origins,created_at,last_used_at,revision)
 VALUES (4,'default','Kitchen','jukebox-secret-hash-' || printf('%044d', 0),0,0,'["play","volume"]','[{"days":127,"from":420,"to":1170}]',1,'["http://dash.lan:8123"]',1,2,1);
INSERT INTO api_key_cards(key_id,card_id,position) VALUES (4,'CardB',0),(4,'CardA',1);
INSERT INTO command_log(id,at,player_id,player_name,action,detail,source_kind,source_id,source_name,via,client_ip,result) VALUES (9,5,'jukebox-activity-private','','play','{}','jukebox',4,'Kitchen','jukebox','192.168.1.20','sent');
INSERT INTO api_key_players(key_id,player_id) VALUES (4,'visible'),(4,'hidden-private'),(4,'inactive-private');
INSERT INTO listening_days(day,player_id,card_id,milliseconds,chapters,sessions,hours) VALUES ('2026-10-30','visible','CardA',60000,1,1,'[0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0]'),('2026-10-30','hidden-private','CardA',60000,1,1,'[0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0]');
INSERT INTO listening_finishes(scope,card_id,finished_at,row_start,chapters,ticked) VALUES ('','CardA',9,8,1,'["01"]'),('visible','CardA',9,8,1,'["01"]'),('hidden-private','CardA',9,8,1,'["01"]');
