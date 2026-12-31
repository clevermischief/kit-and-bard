// Recording a chapter with this device's microphone: which kind of file the browser
// records, how long a recording may run, what its file is called, and whether this page
// may ask for the microphone at all.

/** A kind of file a browser records. */
export interface RecordType {
  type: string; // what the browser is asked for
  kept: string; // the type the file is kept and sent under
  ending: string;
  converted: boolean; // Yoto is not known to take it, so the server must make an MP3 of it
  unless?: string; // a type whose being recorded rules this one out
}

// In the order they are asked for: what goes to Yoto as it is comes first. MP4 is asked
// for with its codec named, because a browser that also records WebM may put Opus in an
// MP4 when none is named, and Yoto is not known to take that. Only a browser that records
// no WebM at all, an older iPhone's, is asked for MP4 plainly: it puts AAC in it.
export const RECORD_TYPES: readonly RecordType[] = [
  { type: "audio/mp4;codecs=mp4a.40.2", kept: "audio/mp4", ending: "m4a", converted: false },
  { type: "audio/ogg;codecs=opus", kept: "audio/ogg", ending: "ogg", converted: false },
  { type: "audio/webm;codecs=opus", kept: "audio/webm", ending: "webm", converted: true },
  { type: "audio/webm", kept: "audio/webm", ending: "webm", converted: true },
  {
    type: "audio/mp4",
    kept: "audio/mp4",
    ending: "m4a",
    converted: false,
    unless: "audio/webm",
  },
];

/** The kind of file this browser records, or null when it records none that can be used.
 *  converts says the server makes an MP3 of a recording; without that, a kind Yoto
 *  is not known to take is not recorded at all. */
export function recordType(
  supported: (type: string) => boolean,
  converts: boolean,
): RecordType | null {
  return (
    RECORD_TYPES.find(
      (t) => (converts || !t.converted) && supported(t.type) && !(t.unless && supported(t.unless)),
    ) ?? null
  );
}

const LONGEST = 3600;

/** How many seconds one recording may run: an hour, or one track's limit when that is less. */
export function recordLimit(trackSeconds: number): number {
  return Math.max(1, Math.min(LONGEST, Math.floor(trackSeconds)));
}

const two = (n: number): string => String(n).padStart(2, "0");

/** The name a recording's file is kept under: the chapter's name without what a file name
 *  cannot hold, then the day and time it was made. */
export function recordingFile(title: string, ending: string, made: Date): string {
  const name = [...title]
    .filter((c) => c >= " " && c !== "\u007f" && !'\\/:*?"<>|'.includes(c))
    .join("")
    .replace(/\s+/g, " ")
    .trim()
    .slice(0, 80)
    .trim();
  const day = `${made.getFullYear()}-${two(made.getMonth() + 1)}-${two(made.getDate())}`;
  return `${name} ${day} ${two(made.getHours())}.${two(made.getMinutes())}.${ending}`.trim();
}

/** Why the microphone could not be used, as a code. */
export function recordFailure(e: unknown): string {
  const name = e instanceof Error ? e.name : "";
  if (name === "NotAllowedError" || name === "SecurityError") return "record_denied";
  if (name === "NotFoundError" || name === "OverconstrainedError") return "record_no_microphone";
  if (name === "NotReadableError" || name === "AbortError") return "record_in_use";
  return "record_failed";
}

/** The one address whose page the server lets ask for the microphone. */
export const RECORD_PAGE = "/studio";

/** Whether a page loaded from this address may ask for the microphone. A page the parent
 *  reached from another part of the app was loaded there, and has to load again. */
export function pageMayRecord(loaded: string): boolean {
  try {
    return new URL(loaded, "https://app.invalid").pathname === RECORD_PAGE;
  } catch {
    return false;
  }
}

const MARK = "kb-record-after-load",
  FRESH = 30_000; // ms a mark left before a reload is still acted on

/** Leaves a mark, before the page loads again, that the parent asked to record. */
export function markRecord(store: Pick<Storage, "setItem">, now: number): void {
  store.setItem(MARK, String(now));
}

/** Takes the mark away, and answers whether it was left just now. */
export function takeRecordMark(
  store: Pick<Storage, "getItem" | "removeItem">,
  now: number,
): boolean {
  const at = Number(store.getItem(MARK) ?? "");
  store.removeItem(MARK);
  return Number.isFinite(at) && at > 0 && now >= at && now - at <= FRESH;
}
