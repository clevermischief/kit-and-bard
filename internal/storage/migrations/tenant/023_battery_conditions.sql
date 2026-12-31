

ALTER TABLE battery_log ADD COLUMN day_mode INTEGER CHECK(day_mode IN (0,1));
ALTER TABLE battery_log ADD COLUMN streaming INTEGER CHECK(streaming IN (0,1));
ALTER TABLE battery_log ADD COLUMN sleep_timer INTEGER CHECK(sleep_timer IN (0,1));
ALTER TABLE battery_log ADD COLUMN headphones INTEGER CHECK(headphones IN (0,1));
ALTER TABLE battery_log ADD COLUMN bluetooth INTEGER CHECK(bluetooth IN (0,1));
ALTER TABLE battery_log ADD COLUMN nightlight INTEGER CHECK(nightlight IN (0,1));
ALTER TABLE battery_log ADD COLUMN day_bright INTEGER CHECK(day_bright BETWEEN 0 AND 255);
ALTER TABLE battery_log ADD COLUMN night_bright INTEGER CHECK(night_bright BETWEEN 0 AND 255);
ALTER TABLE battery_log ADD COLUMN dim_timeout INTEGER CHECK(dim_timeout BETWEEN 0 AND 86400);
ALTER TABLE battery_log ADD COLUMN shutdown_timeout INTEGER CHECK(shutdown_timeout BETWEEN 0 AND 86400);
ALTER TABLE battery_log ADD COLUMN conditions_at INTEGER NOT NULL DEFAULT 0 CHECK(conditions_at >= 0 AND conditions_at <= at);
DELETE FROM battery_context;
UPDATE battery_settings SET card_context = 0;
PRAGMA user_version = 23;
