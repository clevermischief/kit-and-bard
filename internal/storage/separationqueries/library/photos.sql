-- name: ReadCardPhotos :many
SELECT CAST(json_array(card_id) AS TEXT) AS cursor,
    CAST(json_object('card_id',card_id,'tenant_id',tenant_id,'photo_key',photo_key,'preferred',preferred,'jpeg',hex(jpeg)) AS TEXT) AS record
FROM card_photos WHERE card_id >= json_extract(CAST(sqlc.arg(after_key) AS TEXT),'$[0]')
AND (CAST(sqlc.arg(first_page) AS INTEGER) = 1 OR card_id > json_extract(CAST(sqlc.arg(after_key) AS TEXT),'$[0]'))
ORDER BY card_id LIMIT 4;

-- name: ClearCardPhotos :exec
DELETE FROM card_photos;

-- name: ImportCardPhotos :exec
INSERT INTO card_photos(card_id,tenant_id,photo_key,preferred,jpeg)
VALUES(json_extract(CAST(sqlc.arg(record) AS TEXT),'$.card_id'),json_extract(CAST(sqlc.arg(record) AS TEXT),'$.tenant_id'),
json_extract(CAST(sqlc.arg(record) AS TEXT),'$.photo_key'),json_extract(CAST(sqlc.arg(record) AS TEXT),'$.preferred'),
unhex(json_extract(CAST(sqlc.arg(record) AS TEXT),'$.jpeg')));
