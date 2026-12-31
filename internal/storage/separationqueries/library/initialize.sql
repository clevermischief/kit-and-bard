-- name: InitializeLibraryState :exec
INSERT INTO library_state (id,synced_at) VALUES (1, 0);

-- name: InitializeRelationshipState :exec
INSERT INTO card_relationship_state (id,revision) VALUES (1, 0);
