SELECT name FROM sqlite_master WHERE type = 'table' AND name IN ('yoto_accounts', 'sessions', 'notify_channels', 'connected_services', 'checkin_settings') ORDER BY name;
