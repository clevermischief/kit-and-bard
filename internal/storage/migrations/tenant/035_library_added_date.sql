-- Keep the earliest evidence for this membership separately from the provider date used by embargoes.
ALTER TABLE library_cards ADD COLUMN earliest_added_at INTEGER CHECK (earliest_added_at >= 0);
UPDATE library_cards SET earliest_added_at = (
    SELECT min(evidence) FROM (
        SELECT added_at AS evidence
        UNION ALL SELECT changed_at
        UNION ALL SELECT nullif(first_seen, 0)
        UNION ALL SELECT nullif(synced_at, 0) FROM library_state WHERE id = 1
    )
);
PRAGMA user_version = 35;
