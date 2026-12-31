INSERT INTO players (device_id, tenant_id, name, product_type, alias, sort_order,
                     hidden, active, last_card_id, battery, charging, volume, observed_at)
VALUES ('invented-player', 'default', 'Original shelf', 'minie', 'Reading nook', 0,
        1, 1, 'CardA', 0, 0, 25, 1800000000000);
UPDATE player_collection SET revision = 7 WHERE id = 1;
