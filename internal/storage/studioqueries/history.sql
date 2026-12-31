-- name: AddSnapshot :exec
INSERT INTO card_snapshots(digest, compressed, raw_bytes) VALUES(?,?,?) ON CONFLICT(digest) DO NOTHING;
-- name: RevisionHead :one
SELECT * FROM card_revisions WHERE card_id=? ORDER BY revision DESC LIMIT 1;
-- name: RecordRevision :exec
INSERT INTO card_revisions(card_id,revision,digest,source,changed_at,observed_at,restored_from,title) VALUES(?,?,?,?,?,?,?,?);
-- name: ReadRevision :one
SELECT r.*, s.compressed, s.raw_bytes FROM card_revisions r JOIN card_snapshots s USING(digest)
WHERE r.card_id=? AND r.revision=?;
-- name: RevisionTimeline :many
SELECT * FROM card_revisions WHERE card_id=? ORDER BY revision DESC;
-- name: RevisionSummaries :many
SELECT r.*, EXISTS(SELECT 1 FROM myo_drafts d WHERE d.card_id=r.card_id) AS drafted,
 EXISTS(SELECT 1 FROM card_revisions e WHERE e.card_id=r.card_id AND e.source='sync') AS external_changes
FROM card_revisions r JOIN (SELECT card_id, MAX(revision) AS latest FROM card_revisions GROUP BY card_id) h
 ON r.card_id=h.card_id AND r.revision=h.latest;
-- name: RevisionDiskBytes :one
SELECT CAST(COALESCE(SUM(length(compressed)), 0) AS INTEGER) FROM card_snapshots;
-- name: LegacyUndoHistory :many
SELECT * FROM myo_card_versions ORDER BY card_id, id LIMIT 8;
-- name: UnseededCardBodies :many
SELECT c.card_id,c.body,c.updated_at,c.indexed_at FROM myo_cards c WHERE (c.editable=1 OR c.made_here=1) AND c.body!=''
AND c.card_id > ? AND NOT EXISTS(SELECT 1 FROM card_revisions r WHERE r.card_id=c.card_id AND r.source!='legacy') ORDER BY c.card_id LIMIT 8;

-- name: CurrentOwnIconUses :many
WITH chapters AS (
 SELECT c.card_id,c.title AS card_title,CAST(json_extract(ch.value,'$') AS TEXT) AS chapter,
   json_extract(ch.value,'$.display.icon16x16') AS chapter_icon
 FROM myo_cards c,json_each(COALESCE(json_extract(NULLIF(c.body,''),'$.card.content.chapters'),
   json_extract(NULLIF(c.body,''),'$.content.chapters'))) ch
), placements AS (
 SELECT card_id,card_title,json_extract(chapter,'$.title') AS title,chapter_icon AS icon FROM chapters
 UNION ALL
 SELECT card_id,card_title,json_extract(t.value,'$.title'),json_extract(t.value,'$.display.icon16x16')
 FROM chapters,json_each(chapter,'$.tracks') t WHERE json_extract(t.value,'$.display.icon16x16') <> COALESCE(chapter_icon,'')
)
SELECT card_id,card_title,CAST(COALESCE(title,'') AS TEXT) AS title,CAST(icon AS TEXT) AS icon
FROM placements WHERE icon LIKE 'yoto:#%';
