WITH RECURSIVE n(x) AS (VALUES(1) UNION ALL SELECT x+1 FROM n WHERE x < 513)
INSERT INTO library_cards(card_id,tenant_id,title,cover_url,author,series,description,kind,duration,added_at,changed_at,played_at,current_member)
SELECT printf('Batch%04d',x),'default',printf('Title %04d',x),'','','','','official',NULL,NULL,NULL,999999,CASE WHEN x=513 THEN 0 ELSE 1 END FROM n;
