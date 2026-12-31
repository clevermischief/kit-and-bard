-- Connected service secrets sealed with the master key; a restored plain backup has none.
SELECT COUNT(*) FROM connected_services WHERE length(secret) > 0;
