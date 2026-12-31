-- name: CountPrivacyStudioDrafts :one
SELECT COUNT(*) FROM myo_drafts;

-- name: CountPrivacyPixelDrawings :one
SELECT COUNT(*) FROM pixel_drawings;

-- name: CountPrivacyStudioCovers :one
SELECT COUNT(*) FROM covers;

-- name: CountPrivacyConnectedServices :one
SELECT COUNT(*) FROM connected_services;

-- name: PrivacyStudioMediaSummary :one
SELECT COUNT(*) AS count,
       CAST(COALESCE(SUM(bytes), 0) AS INTEGER) AS bytes,
       CAST(COALESCE(MIN(created_at), 0) AS INTEGER) AS oldest
FROM studio_media;
