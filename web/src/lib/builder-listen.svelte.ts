// Listen in an open draft: hearing one chapter or track on the parent's own device
// before the card is made. The parent's own file is played while this page still has it.
// Otherwise it is Yoto's copy, and Yoto gives an address to play only for audio that is on a
// card in the account. Nothing is kept: the file is played from where it already is, and an
// address is used at once.
import { getContext, setContext } from "svelte";
import { record } from "./api";
import { BuilderError, call } from "./builder";
import type { Row } from "./builder-tracks";

/** What Listen plays for a row: the parent's own file ("file"), Yoto's copy by its reference
 *  ("yoto"), a track the edited card already has ("card"), or nothing (""). */
export type ListenSource = "file" | "yoto" | "card" | "";

/** How Listen stands for the row being heard. "later" is audio on no card yet. */
export type ListenState = "" | "loading" | "playing" | "later" | "failed";

// cardKeys are the edited card's chapter and track keys for a row that keeps what the card
// has, or undefined. chapter is the row's chapter when the row is a track.
function cardKeys(row: Row, chapter?: Row): { chapter_key: string; track_key: string } | undefined {
  const item = row.item,
    own = chapter ?? row,
    track = "key" in item && typeof item.key === "string" ? item.key : item.track;
  return item.kept && own.item.chapter && track
    ? { chapter_key: own.item.chapter, track_key: track }
    : undefined;
}

/** What Listen would play for a row. A stream is checked where its address is typed, and a
 *  chapter of several tracks is heard track by track, so both answer nothing. */
export function listenSource(row: Row, chapter?: Row, card = ""): ListenSource {
  if (row.item.stream || row.tracks.length > 0) return "";
  if (row.own) return "file";
  if (row.item.audio) return "yoto";
  return card !== "" && cardKeys(row, chapter) ? "card" : "";
}

async function address(path: string, body: unknown): Promise<string> {
  const url = record(await call(path, "POST", body))["url"];
  if (typeof url !== "string" || url.length > 8192 || !url.startsWith("https://"))
    throw new Error("invalid_response");
  return url;
}

/** The open draft as Listen needs it: the card it edits, or "", and the chapter a track row
 *  belongs to. */
export interface ListenHost {
  readonly editing: string;
  chapterOf(key: number): Row | undefined;
}

/** One draft's Listen: at most one row is heard at a time. */
export class DraftListen {
  key = $state(0); // the row being heard, 0 for none
  url = $state("");
  source = $state<ListenSource>("");
  state = $state<ListenState>("");
  #object = ""; // the address made for the parent's own file, given back on stop
  #turn = 0;

  constructor(private readonly host: ListenHost) {}

  sourceOf(row: Row): ListenSource {
    return listenSource(row, this.host.chapterOf(row.key), this.host.editing);
  }

  /** Starts hearing a row, or stops if it is the one being heard. */
  async toggle(row: Row): Promise<void> {
    const again = this.key === row.key && this.state !== "later" && this.state !== "failed";
    this.stop();
    if (again) return;
    const turn = this.#turn,
      source = this.sourceOf(row);
    if (source === "") return;
    this.key = row.key;
    this.source = source;
    this.state = "loading";
    try {
      const url = await this.#address(row, source);
      if (turn !== this.#turn) {
        if (source === "file") URL.revokeObjectURL(url);
        return;
      }
      if (source === "file") this.#object = url;
      this.url = url;
      this.state = "playing";
    } catch (e) {
      if (turn !== this.#turn) return;
      this.state = e instanceof BuilderError && e.code === "track_not_found" ? "later" : "failed";
    }
  }

  async #address(row: Row, source: ListenSource): Promise<string> {
    if (source === "file" && row.own) return URL.createObjectURL(await row.own.open());
    if (source === "yoto" && row.item.audio)
      return address("/api/v1/builder/audio/listen", { sha256: row.item.audio.sha256 });
    const keys = cardKeys(row, this.host.chapterOf(row.key));
    if (!keys) throw new Error("nothing_to_hear");
    return address(`/api/v1/builder/library/${encodeURIComponent(this.host.editing)}/listen`, keys);
  }

  /** The player could not play what it was given. */
  failed(): void {
    if (this.#object) URL.revokeObjectURL(this.#object);
    this.#object = "";
    this.url = "";
    this.state = "failed";
  }

  stop(): void {
    this.#turn++;
    if (this.#object) URL.revokeObjectURL(this.#object);
    this.#object = "";
    this.key = 0;
    this.url = "";
    this.source = "";
    this.state = "";
  }
}

const LISTEN = Symbol("draft-listen");

/** offerListen gives every row of the open draft the same Listen; the editor calls it. */
export function offerListen(host: ListenHost): DraftListen {
  return setContext(LISTEN, new DraftListen(host));
}

/** draftListen is the open draft's Listen, for a row inside the editor. */
export function draftListen(): DraftListen {
  return getContext<DraftListen>(LISTEN);
}
