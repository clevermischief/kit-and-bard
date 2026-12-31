INSERT INTO players (device_id, tenant_id, name, product_type, alias, sort_order,
                     hidden, active, last_card_id, last_card_version_yoto, battery, charging, volume, observed_at)
VALUES ('invented-player', 'default', 'Original shelf', 'minie', 'Reading nook', 0,
        1, 1, 'CardA', 'v1', 0, 0, 25, 1800000000000);
INSERT INTO card_titles VALUES ('CardA', 'default', 'Invented story', 'v1', 1800000000);
UPDATE player_collection SET revision = 7 WHERE id = 1;
