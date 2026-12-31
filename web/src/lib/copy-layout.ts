// How a connected title's pieces go onto card chapters and tracks. The service cuts
// the pieces for the layout the parent chose; this lays them out, and the draft's own
// several-cards split spreads the chapters over cards (a chapter is never split):
// - whole: one chapter that plays straight through, holding as many pieces as one card
//   takes, then another for the next card;
// - parts: one chapter per book chapter or song, a chapter cut into several pieces (one
//   over an hour) holding each as a track;
// - chunks: one chapter per piece, titled by the book chapters it holds.
import type { BuilderCopyPlanPiece, BuilderLimits } from "./api/types.gen";
import type { CopyLayout } from "./copies";
import { m } from "./paraglide/messages.js";

// BITRATE is what a piece of unstated size is counted at: the 192 kbit/s MP3 asked for.
export const BITRATE = 192000 / 8;

export interface CopiedTrack {
  title: string;
  piece: BuilderCopyPlanPiece;
}
export interface CopiedChapter {
  title: string;
  tracks: CopiedTrack[];
}

export function pieceBytes(piece: BuilderCopyPlanPiece): number {
  return piece.bytes > 0 ? piece.bytes : Math.round(piece.seconds * BITRATE);
}

function clip(title: string, max: number): string {
  return [...title.trim()].slice(0, max).join("");
}

// cut is "which of how many" for a piece of a chapter cut in several, or null.
function cut(piece: BuilderCopyPlanPiece): [number, number] | null {
  const [n, of] = piece.of_part;
  return n !== undefined && of !== undefined && of > 1 ? [n, of] : null;
}

function pieceTitle(piece: BuilderCopyPlanPiece): string {
  return piece.title.trim() || m.copy_title_piece({ number: piece.number });
}

// trackTitle names one piece: its own title, with which of how many when its chapter was cut.
function trackTitle(piece: BuilderCopyPlanPiece): string {
  const part = cut(piece);
  return part
    ? m.copy_title_cut({ title: pieceTitle(piece), n: part[0], of: part[1] })
    : pieceTitle(piece);
}

// chunkTitle names a chunk by the book chapters it holds, else as the service named it.
export function chunkTitle(piece: BuilderCopyPlanPiece): string {
  const first = piece.parts[0],
    last = piece.parts[piece.parts.length - 1];
  if (piece.parts.length > 1 && first !== undefined && last !== undefined)
    return m.copy_title_chapters({ first, last });
  return trackTitle(piece);
}

// wholeChapters fills each chapter with pieces until the next would pass one card's tracks,
// length or size.
function wholeChapters(
  pieces: BuilderCopyPlanPiece[],
  title: string,
  limits: BuilderLimits,
): CopiedChapter[] {
  const chapters: CopiedChapter[] = [];
  let current: CopiedChapter | null = null,
    seconds = 0,
    bytes = 0;
  for (const piece of pieces) {
    const full =
      current !== null &&
      (current.tracks.length + 1 > limits.tracks ||
        seconds + piece.seconds > limits.card_seconds ||
        bytes + pieceBytes(piece) > limits.card_bytes);
    if (current === null || full) {
      current = { title, tracks: [] };
      chapters.push(current);
      seconds = 0;
      bytes = 0;
    }
    current.tracks.push({ title: trackTitle(piece), piece });
    seconds += piece.seconds;
    bytes += pieceBytes(piece);
  }
  return chapters;
}

// partChapters keeps the pieces of one cut chapter together as its tracks.
function partChapters(pieces: BuilderCopyPlanPiece[]): CopiedChapter[] {
  const chapters: CopiedChapter[] = [];
  let key = "";
  for (const piece of pieces) {
    const part = cut(piece),
      next = part ? JSON.stringify(piece.parts) : "";
    const last = chapters[chapters.length - 1];
    if (last && part && part[0] > 1 && next === key)
      last.tracks.push({ title: trackTitle(piece), piece });
    else chapters.push({ title: pieceTitle(piece), tracks: [{ title: trackTitle(piece), piece }] });
    key = next;
  }
  for (const chapter of chapters) {
    const only = chapter.tracks[0];
    if (chapter.tracks.length === 1 && only) only.title = chapter.title;
  }
  return chapters;
}

// layOut maps a plan onto card chapters, each with one or more tracks, titles cut to the
// longest a card allows.
export function layOut(
  pieces: BuilderCopyPlanPiece[],
  layout: CopyLayout,
  title: string,
  limits: BuilderLimits,
): CopiedChapter[] {
  let chapters: CopiedChapter[];
  if (layout === "whole") chapters = wholeChapters(pieces, title, limits);
  else if (layout === "parts") chapters = partChapters(pieces);
  else
    chapters = pieces.map((piece) => ({
      title: chunkTitle(piece),
      tracks: [{ title: chunkTitle(piece), piece }],
    }));
  return chapters.map((chapter) => ({
    title: clip(chapter.title, limits.title_max),
    tracks: chapter.tracks.map((t) => ({ ...t, title: clip(t.title, limits.title_max) })),
  }));
}

/** The titles of the chapters a book with its own chapter marks is cut into, one for each
 *  piece, named as a connected title's are: its chapter's own title, "Chapters 2 to
 *  4" when it holds several, and which of how many when one long chapter was cut. */
export function bookTitles(pieces: BuilderCopyPlanPiece[], max: number): string[] {
  return pieces.map((piece) => clip(chunkTitle(piece), max));
}

export interface CopySummary {
  bytes: number;
  seconds: number;
  tracks: number;
  cards: number;
}

// summarize counts what the copy puts in the draft, and how many cards it takes as the
// several-cards split will spread its chapters: a new card when the next chapter would
// pass the tracks, length or size of one.
export function summarize(chapters: CopiedChapter[], limits: BuilderLimits): CopySummary {
  const out: CopySummary = { bytes: 0, seconds: 0, tracks: 0, cards: 0 };
  let tracks = 0,
    seconds = 0,
    bytes = 0;
  for (const chapter of chapters) {
    const s = chapter.tracks.reduce((sum, t) => sum + t.piece.seconds, 0),
      b = chapter.tracks.reduce((sum, t) => sum + pieceBytes(t.piece), 0);
    const full =
      tracks + chapter.tracks.length > limits.tracks ||
      seconds + s > limits.card_seconds ||
      bytes + b > limits.card_bytes;
    if (out.cards === 0 || (tracks > 0 && full)) {
      out.cards++;
      tracks = 0;
      seconds = 0;
      bytes = 0;
    }
    tracks += chapter.tracks.length;
    seconds += s;
    bytes += b;
    out.tracks += chapter.tracks.length;
    out.seconds += s;
    out.bytes += b;
  }
  return out;
}
