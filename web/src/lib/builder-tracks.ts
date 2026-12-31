// A chapter's own tracks in an open draft. Each track has a row of its own, whose
// item is the track inside its chapter's item.tracks, so uploads, stream checks and icons
// work on a track as on a chapter, and saving the draft saves the tracks.
import type {
  BuilderLimits,
  BuilderStreamCheck,
  BuilderWebIconCheck,
  Item,
  Stream,
  Track,
} from "./api/types.gen";
import { fileStem } from "./builder";
import type { UploadRow } from "./builder-uploads.svelte";
import { expand, type Picked } from "./picked";
import type { PickedStream } from "./service-picker";

// Row is one chapter of an open draft, or one of its tracks.
export interface Row extends UploadRow {
  check: BuilderStreamCheck | null; // the last stream check
  checking: boolean;
  checkTimer?: ReturnType<typeof setTimeout>;
  webCheck: BuilderWebIconCheck | null; // the last check of the chapter's web icon
  copyState?: string | undefined; // a copied piece's state while it is on its way
  own?: Picked; // the parent's own file, kept while this page is open so it can be heard
  // tracks are the rows of the chapter's own tracks; each one's item is the track in
  // this row's item.tracks, so uploads, stream checks and icons work on them as on chapters.
  tracks: Row[];
}

// TrackHost is the open draft the track operations work on.
export interface TrackHost {
  rows(): Row[];
  limits(): BuilderLimits; // a function: the session sets its limits after its fields
  row(item: Item, file?: Picked): Row;
  changed(): void;
  pump(): void;
}

// chapterTrack is track i of a row's chapter as the draft holds it. A track is shaped as an
// item without a chapter's own fields.
export function chapterTrack(row: Row, i: number): Item {
  return (row.item.tracks ?? [])[i] as Item;
}

// chapterOf is the chapter row a track row belongs to, or undefined.
export function chapterOf(rows: readonly Row[], key: number): Row | undefined {
  return rows.find((row) => row.tracks.some((t) => t.key === key));
}

// canAddTracks: a chapter takes tracks unless its own file, or its own copied piece,
// is still on its way, because a new chapter's own file becomes its first track.
export function canAddTracks(row: Row): boolean {
  // A kept chapter from a draft opened before its track key was known cannot become tracks.
  return (
    row.progress === null &&
    !row.item.upload &&
    !(row.file && !row.item.audio) &&
    !(row.item.copy && !row.item.audio) &&
    !(row.item.kept && !row.item.track)
  );
}

// firstTrack is a chapter's own file or stream as a track titled as the chapter, or
// undefined when it has none. On an edited chapter it is the chapter's own track, found
// again by its key when the card is saved.
function firstTrack(item: Item): Track | undefined {
  const { audio, stream, kept, loudnorm, track: key } = item;
  if (!audio && !stream && !kept) return undefined;
  const first: Track = { title: item.title };
  if (key) {
    first.key = key;
    if (stream) first.stream = stream;
    else
      first.kept = kept ?? {
        tracks: 1,
        seconds: audio?.duration ?? 0,
        bytes: audio?.file_size ?? 0,
      };
    return first;
  }
  if (audio) first.audio = audio;
  if (stream) first.stream = stream;
  if (loudnorm !== undefined && loudnorm !== null) first.loudnorm = loudnorm;
  return first;
}

// startTracks turns a chapter's own file or stream into its first track so more can follow.
function startTracks(host: TrackHost, row: Row): void {
  if (row.item.tracks?.length) return;
  row.item.tracks = [];
  const first = firstTrack(row.item);
  if (first?.audio && row.item.copy) first.copy = row.item.copy; // where a copied piece came from stays with it
  delete row.item.audio;
  delete row.item.stream;
  delete row.item.loudnorm;
  delete row.item.kept;
  delete row.item.track;
  delete row.item.copy;
  if (!first) return;
  row.item.tracks.push(first);
  const moved = host.row(chapterTrack(row, 0));
  moved.check = row.check;
  row.check = null;
  if (row.own) moved.own = row.own; // the file goes with its audio
  delete row.own;
  row.tracks.push(moved);
}

// trackCount is how many tracks a chapter holds, counting its own file or stream, which
// becomes its first track when tracks are added.
export function trackCount(row: Row): number {
  return row.tracks.length > 0
    ? row.tracks.length
    : row.item.audio || row.item.stream || row.item.kept
      ? 1
      : 0;
}

// pushTrack adds a track to the end of a chapter, with a row of its own.
export function pushTrack(host: TrackHost, row: Row, track: Track, file?: Picked): Row {
  startTracks(host, row);
  row.item.tracks?.push(track);
  const added = host.row(chapterTrack(row, (row.item.tracks?.length ?? 1) - 1), file);
  row.tracks.push(added);
  return added;
}

function chapter(host: TrackHost, key: number): Row | undefined {
  const row = host.rows().find((r) => r.key === key);
  return row && canAddTracks(row) ? row : undefined;
}

// addTrackFiles adds one track per audio file to a chapter, in name order, opening any zip,
// and answers the names it could not take.
export async function addTrackFiles(
  host: TrackHost,
  key: number,
  files: File[],
): Promise<string[]> {
  const row = chapter(host, key);
  if (!row) return files.map((f) => f.name);
  const { picked, refused } = await expand(files);
  for (const file of picked) {
    if (
      file.size > host.limits().upload_bytes ||
      file.type === "" ||
      row.tracks.length >= host.limits().tracks
    ) {
      refused.push(file.name);
      continue;
    }
    pushTrack(host, row, { title: fileStem(file.name) }, file);
  }
  host.changed();
  host.pump();
  return refused;
}

// streamOf is a draft stream for an address picked from a connected service, with
// the format the service named when it named one a card takes.
export function streamOf(picked: PickedStream): Stream {
  return picked.format ? { url: picked.url, format: picked.format } : { url: picked.url };
}

// addTrackStream adds a stream track to a chapter. Its address is typed next, unless it was
// picked from a connected service; then the added row is answered, to be checked.
export function addTrackStream(
  host: TrackHost,
  key: number,
  picked?: PickedStream,
): Row | undefined {
  const row = chapter(host, key);
  if (!row || row.tracks.length >= host.limits().tracks) return undefined;
  const added = pushTrack(
    host,
    row,
    picked ? { title: picked.title, stream: streamOf(picked) } : { title: "", stream: { url: "" } },
  );
  host.changed();
  return picked ? added : undefined;
}

export function removeTrack(host: TrackHost, key: number): void {
  const row = chapterOf(host.rows(), key);
  if (!row) return;
  const i = row.tracks.findIndex((t) => t.key === key);
  clearTimeout(row.tracks[i]?.checkTimer);
  row.tracks.splice(i, 1);
  row.item.tracks?.splice(i, 1);
  if (row.item.tracks?.length === 0) delete row.item.tracks;
  host.changed();
}

export function moveTrack(host: TrackHost, key: number, by: -1 | 1): void {
  const row = chapterOf(host.rows(), key),
    tracks = row?.item.tracks;
  if (!row || !tracks) return;
  const i = row.tracks.findIndex((t) => t.key === key),
    j = i + by;
  const a = row.tracks[i],
    b = row.tracks[j],
    ta = tracks[i],
    tb = tracks[j];
  if (!a || !b || !ta || !tb) return;
  row.tracks[i] = b;
  row.tracks[j] = a;
  tracks[i] = tb;
  tracks[j] = ta;
  // The rows follow the tracks to their new places in the draft.
  a.item = chapterTrack(row, j);
  b.item = chapterTrack(row, i);
  host.changed();
}
