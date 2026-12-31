-- Alert channel secrets sealed with the master key; a restored plain backup has none.
SELECT COUNT(*) FROM notify_channels WHERE length(secret) > 0;
