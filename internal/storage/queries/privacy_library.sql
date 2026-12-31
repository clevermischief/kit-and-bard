-- name: CountPrivacyLibraryCards :one
SELECT COUNT(*) FROM library_cards WHERE current_member = 1;

-- name: CountPrivacyCardAnnotations :one
SELECT COUNT(*) FROM card_annotations;

-- name: CountPrivacyCardPhotos :one
SELECT COUNT(*) FROM card_photos;
