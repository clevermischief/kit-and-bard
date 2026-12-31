-- A backup never carries a Yoto sign-in: each grant row reads as never linked.
UPDATE yoto_accounts SET refresh_cipher = X'', client_id = '', redirect_uri = '', access_expires_at = 0, refresh_in_progress = 0, status = 'not_linked';
