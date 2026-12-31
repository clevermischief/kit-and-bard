-- Household display preference only; never sent to player hardware.
ALTER TABLE players ADD COLUMN shell_colour TEXT NOT NULL DEFAULT ''
    CHECK (shell_colour IN ('', 'sage', 'blue', 'orange', 'purple', 'pink', 'red', 'green', 'yellow', 'white', 'charcoal'));
PRAGMA user_version = 5;
