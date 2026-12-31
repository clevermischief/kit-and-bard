INSERT INTO library_state(id,synced_at,quarantine_disabled) VALUES(1,300,0)
ON CONFLICT(id) DO UPDATE SET synced_at=300;
INSERT INTO library_cards(card_id,tenant_id,title,cover_url,author,series,description,kind,first_seen,seen_after,gift_released,hold_after)
VALUES ('Baseline','default','Existing','','','','','official',100,0,0,0),
       ('Held','default','Parents choice','','','','','myo',100,0,0,200),
       ('New','default','New title','','','','','myo',300,200,0,0),
       ('Released','default','Already released','','','','','official',300,200,1,0);
