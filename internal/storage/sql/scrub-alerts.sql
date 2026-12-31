-- A plain backup leaves out alert channel addresses and tokens.
UPDATE notify_channels SET secret = X'';
