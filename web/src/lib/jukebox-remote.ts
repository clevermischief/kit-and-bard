// The jukebox remote's small rules: its time line and where its chapter list rests.

/** Wait after the last touch in the chapter list before it returns to what is playing. */
export const CHAPTER_REFOCUS_MS = 30000;

/** A time as m:ss, or h:mm:ss from an hour. */
export function trackClock(seconds: number): string {
  const s = Math.max(0, Math.floor(seconds)),
    h = Math.floor(s / 3600),
    min = Math.floor((s % 3600) / 60),
    sec = s % 60;
  return h > 0
    ? `${h}:${String(min).padStart(2, "0")}:${String(sec).padStart(2, "0")}`
    : `${min}:${String(sec).padStart(2, "0")}`;
}

/** Where the chapter list rests: the playing chapter one row down from the top, so the
 *  chapter before it still shows; a list one row high shows the playing one itself. Rows
 *  are offsets from the list's top. */
export function chapterScroll(
  rows: number[],
  playing: number,
  maxScroll: number,
  lead = 1,
): number {
  if (playing < 0 || playing >= rows.length) return 0;
  const target = rows[Math.max(0, playing - lead)] ?? 0;
  return Math.min(Math.max(0, target), Math.max(0, maxScroll));
}
