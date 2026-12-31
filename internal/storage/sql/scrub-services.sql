-- A plain backup leaves out connected services' addresses and keys, as it does alert channels'.
UPDATE connected_services SET secret = X'';
