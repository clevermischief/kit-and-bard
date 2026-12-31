CREATE TRIGGER require_durable_accounts BEFORE UPDATE ON yoto_accounts
WHEN (SELECT synchronous FROM pragma_synchronous) != 2
BEGIN
    SELECT RAISE(ABORT, 'credential write was not synchronous FULL');
END;
