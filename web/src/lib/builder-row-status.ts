// What a chapter's or track's audio is doing, in the parent's language.
import { duration } from "./builder";
import { failureLabel } from "./builder-labels";
import { fromFile, speedText } from "./fit";
import type { Row } from "./builder-session.svelte";
import { m } from "./paraglide/messages.js";

export function rowStatus(row: Row): string {
  if (row.failure) return failureLabel(row.failure);
  if (row.progress !== null)
    return m.builder_item_uploading({ percent: Math.round(row.progress * 100) });
  if (row.item.upload) return m.builder_item_transcoding();
  if (row.item.copy && !row.item.audio)
    return fromFile(row.item.copy) ? madeStatus(row.copyState) : copyStatus(row.copyState);
  if (row.item.kept && "key" in row.item && row.item.key)
    return m.builder_track_on_card({ duration: duration(row.item.kept.seconds) });
  if (row.item.kept)
    return m.builder_item_kept({
      tracks: row.item.kept.tracks,
      duration: duration(row.item.kept.seconds),
    });
  if (row.item.audio) return readyStatus(row.item.audio.duration, row.item.copy?.tempo ?? 100);
  if (row.file) return m.builder_item_waiting();
  return "";
}

/** What a chapter's closed row says under its title: how its audio stands, or what kind of
 *  chapter it is. A chapter of several tracks answers for all of them. */
export function rowSummary(row: Row): { text: string; failed: boolean } {
  if (row.tracks.length > 0) {
    if (row.tracks.some((track) => track.failure !== ""))
      return { text: m.builder_item_tracks_look(), failed: true };
    const count = row.tracks.length;
    return {
      text: count === 1 ? m.builder_item_tracks_one() : m.builder_item_tracks_count({ count }),
      failed: false,
    };
  }
  if (row.failure) return { text: failureLabel(row.failure), failed: true };
  if (row.item.stream) return { text: m.builder_item_stream(), failed: false };
  return { text: rowStatus(row) || m.builder_item_no_audio(), failed: false };
}

// canRetry: a failed upload can be sent again while its file is still open here, or its
// transcode asked about again; a copied piece can always be tried again.
export function canRetry(row: Row): boolean {
  return (
    row.failure !== "" &&
    (row.file !== undefined ||
      row.item.upload !== undefined ||
      (row.item.copy !== undefined && !row.item.audio))
  );
}

// readyStatus is a chapter whose audio Yoto has. Audio Studio made to play faster says so
// wherever its length is shown.
function readyStatus(seconds: number, tempo: number): string {
  if (tempo > 100)
    return m.builder_item_ready_faster({ duration: duration(seconds), speed: speedText(tempo) });
  return m.builder_item_ready({ duration: duration(seconds) });
}

// madeStatus is where a piece made from a kept file stands.
function madeStatus(state: string | undefined): string {
  if (state === "copying") return m.builder_fit_making();
  if (state === "transcoding") return m.builder_item_transcoding();
  return m.builder_fit_waiting();
}

// copyStatus is where a piece copied from a connected service stands.
function copyStatus(state: string | undefined): string {
  if (state === "preparing") return m.builder_copy_preparing();
  if (state === "copying") return m.builder_copy_copying();
  if (state === "transcoding") return m.builder_item_transcoding();
  return m.builder_copy_waiting();
}
