// The rules for making a parent's own file fit a card: which files need it, which
// speeds and chapter lengths are offered, and what the chapters are called. Pure: the
// server lays the file out and makes the pieces (kept-audio.ts).
import type { BuilderLimits, Copy } from "./api/types.gen";

// TEMPOS are the speeds offered, in hundredths of the recorded one: up to a quarter faster.
export const TEMPOS = [100, 105, 110, 115, 120, 125] as const;
// LENGTHS are the chapter lengths offered, in minutes of listening; 0 is as long as fits.
export const LENGTHS = [0, 30, 20, 10] as const;
// OWN is the choice of the file's own chapters, offered for a file that marks them.
export const OWN = -1;

/** How the server is asked to lay a file out for a choice of chapters: at the file's own
 *  chapter marks, into the fewest chapters that fit, or into chapters of about so many
 *  minutes of listening. */
export function fitLayout(choice: number): {
  layout: "parts" | "whole" | "chunks";
  target: number;
} {
  if (choice === OWN) return { layout: "parts", target: 0 };
  return choice > 0 ? { layout: "chunks", target: choice * 60 } : { layout: "whole", target: 0 };
}

/** The choice a file opens with: its own chapters when it marks any, else as long as fits. */
export function firstChoice(chapters: number): number {
  return chapters > 0 ? OWN : 0;
}

// SLACK is how far over a track's time a file may run and still go as it is: an hour-long
// file is rarely an hour to the second.
const SLACK = 1;

/** Whether a file is too big or too long for one track. seconds is null when the browser
 *  could not read its length: such a file goes the usual way. */
export function needsFit(size: number, seconds: number | null, limits: BuilderLimits): boolean {
  if (size > limits.upload_bytes) return true;
  return seconds !== null && seconds > limits.track_seconds + SLACK;
}

/** How long seconds of a file play for at a speed. */
export function plays(seconds: number, tempo: number): number {
  return (seconds * 100) / Math.max(tempo, 100);
}

/** The slowest speed offered at which seconds of a file play within room seconds: 100 when
 *  it fits as recorded, 0 when even the fastest does not. */
export function tempoToFit(seconds: number, room: number): number {
  // A thousandth of a second of room, so a book that fits exactly is not thrown by rounding.
  return TEMPOS.find((tempo) => plays(seconds, tempo) <= room + 0.001) ?? 0;
}

/** A speed as a parent reads it: 125 is "1.25", 110 is "1.1". */
export function speedText(tempo: number): string {
  return String(Math.max(tempo, 100) / 100);
}

/** A file's name without its ending: "Our Book.m4b" is "Our Book". */
export function stem(name: string): string {
  const dot = name.lastIndexOf(".");
  return (dot > 0 ? name.slice(0, dot) : name).trim();
}

/** The titles of the chapters a file is cut into: the file's own name for one, and that
 *  name with each part's number for several. part words one title; the name gives way so
 *  each stays within max characters. */
export function fitTitles(
  name: string,
  count: number,
  max: number,
  part: (name: string, n: number) => string,
): string[] {
  const base = stem(name),
    clip = (title: string) => [...title].slice(0, max).join("");
  if (count <= 1) return [clip(base)];
  return Array.from({ length: count }, (_, i) => {
    const over = [...part(base, i + 1)].length - max;
    const short =
      over > 0 ? [...base].slice(0, Math.max(0, [...base].length - over)).join("") : base;
    return clip(part(short.trim(), i + 1));
  });
}

/** Whether a chapter's record is of audio Studio made from the parent's own file, and not a
 *  piece of a connected service's title: such a record names no title. */
export function fromFile(copy: Copy | null | undefined): copy is Copy {
  return copy !== undefined && copy !== null && copy.item === "";
}
