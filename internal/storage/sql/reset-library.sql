DELETE FROM card_details;
DELETE FROM card_photos;
DELETE FROM card_annotations;
DELETE FROM card_version_members;
DELETE FROM card_series_settings;
DELETE FROM library_cards;
UPDATE library_state SET synced_at = 0 WHERE id = 1;
UPDATE card_relationship_state SET revision = 0 WHERE id = 1;
