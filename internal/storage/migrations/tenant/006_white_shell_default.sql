-- Empty was the old automatic palette choice. Physical players default white;
-- never infer a shell colour from a family nickname.
UPDATE players SET shell_colour = 'white' WHERE shell_colour = '';
PRAGMA user_version = 6;
