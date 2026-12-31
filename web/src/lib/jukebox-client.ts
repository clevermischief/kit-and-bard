import { providerCardID } from "./card-id";
import { shelfPosition } from "./card-order";
// The jukebox page's client. It uses only the jukebox API, with the secret
// from the page's own address as a Bearer header, exactly as any other dashboard would.
import { record } from "./api";
import type {
  HeraldCard,
  HeraldCardDetail,
  HeraldChapter,
  HeraldCommand,
  HeraldPerson,
  HeraldPlayer,
  HeraldPlayersEvent,
  JukeboxState,
} from "./api/types.gen";
import { decodeDayNight, type DayNightFacts } from "./day-night";
import type { ControlFacts } from "./player-controls";
import { THEMES, type Theme } from "./theme";

export const HERALD_API = "/api/herald/v1";

/** A refused or failed request, with the server's error code ("key_paused", ...). */
export class JukeboxRefusal extends Error {
  constructor(
    readonly code: string,
    readonly status: number,
  ) {
    super(code);
  }
}

function text(value: unknown, max: number): string {
  if (typeof value !== "string" || value.length > max) throw new Error("invalid_response");
  return value;
}

function count(value: unknown): number | null {
  if (value === null) return null;
  if (typeof value !== "number" || !Number.isSafeInteger(value))
    throw new Error("invalid_response");
  return value;
}

function flag(value: unknown): boolean {
  if (typeof value !== "boolean") throw new Error("invalid_response");
  return value;
}

// A cover is always one of this server's jukebox art addresses, never another site's.
function cover(value: unknown): string {
  const address = text(value, 256);
  if (address !== "" && !address.startsWith(`${HERALD_API}/art/`))
    throw new Error("invalid_response");
  return address;
}

function list<T>(value: unknown, limit: number, decode: (item: unknown) => T): T[] {
  if (!Array.isArray(value) || value.length > limit) throw new Error("invalid_response");
  return value.map(decode);
}

// Fields a newer server sends; an older one reads as unknown.
function optionalFlag(value: unknown): boolean {
  return value === undefined ? false : flag(value);
}

export function decodeJukeboxPlayer(value: unknown): HeraldPlayer {
  const row = record(value);
  const charging = row["charging"];
  if (charging !== null && typeof charging !== "boolean") throw new Error("invalid_response");
  const online = flag(row["online"]);
  return {
    id: text(row["id"], 128),
    name: text(row["name"], 200),
    model: text(row["model"], 32),
    shell_colour: text(row["shell_colour"], 32),
    online,
    connection:
      row["connection"] === undefined
        ? online
          ? "online"
          : "unknown"
        : text(row["connection"], 32),
    commandable: optionalFlag(row["commandable"]),
    can_control: flag(row["can_control"]),
    can_control_playback: optionalFlag(row["can_control_playback"] ?? row["can_control"]),
    can_start_card: optionalFlag(row["can_start_card"]),
    card_presence: row["card_presence"] === undefined ? "unknown" : text(row["card_presence"], 32),
    playback: text(row["playback"], 32),
    card_id: text(row["card_id"], 64),
    card_title: text(row["card_title"], 500),
    cover: cover(row["cover"]),
    chapter_key: text(row["chapter_key"], 128),
    chapter_title: text(row["chapter_title"], 500),
    track_key: text(row["track_key"], 128),
    track_title: text(row["track_title"], 500),
    position: count(row["position"]),
    duration: count(row["duration"]),
    position_observed_at: count(row["position_observed_at"]) ?? 0,
    volume: count(row["volume"]),
    ...decodeDayNight(row, online),
    battery: count(row["battery"]),
    charging,
  };
}

/**
 * The player page's view of a jukebox player, for its control rules, volume meter and day and
 * night line. The jukebox never sees the player's command guard, only whether it has
 * one; its volume is a step, which the meter reads as the matching percentage.
 */
export function playerFacts(
  p: HeraldPlayer,
): ControlFacts & DayNightFacts & { volume: number | null } {
  return {
    connection: p.connection,
    control_revision: p.commandable ? "jukebox" : "",
    can_control_playback: p.can_control_playback,
    can_start_card: p.can_start_card,
    active_card_id: p.card_id,
    active_chapter_key: p.chapter_key,
    active_track_key: p.track_key,
    card_presence: p.card_presence,
    duration: p.duration,
    volume_step: p.volume,
    volume_max: p.volume_max,
    can_control_light: false,
    model: p.model,
    playback: p.playback,
    can_refresh: false,
    day_mode: p.day_mode,
    day_night: p.day_night,
    volume: p.volume === null ? null : Math.round((p.volume * 100) / 16),
  };
}

function date(value: unknown): number | null {
  if (value === undefined || value === null) return null;
  if (typeof value !== "number" || !Number.isSafeInteger(value) || value < 0)
    throw new Error("invalid_response");
  return value;
}

function ids(value: unknown): number[] {
  if (value === undefined || value === null) return [];
  return list(value, 64, (item) => {
    const id = count(item);
    if (id === null || id < 1) throw new Error("invalid_response");
    return id;
  });
}

function decodeCard(value: unknown): HeraldCard {
  const row = record(value),
    stars = row["stars"] === undefined ? 0 : count(row["stars"]);
  if (stars === null || stars < 0 || stars > 5) throw new Error("invalid_response");
  return {
    ...shelfPosition(row["shelf_position"]),
    id: providerCardID(row["id"]),
    title: text(row["title"], 500),
    cover: cover(row["cover"]),
    series: row["series"] === undefined ? "" : text(row["series"], 1024),
    added_at: date(row["added_at"]),
    played_at: date(row["played_at"]),
    favourite: optionalFlag(row["favourite"]),
    stars,
    people: ids(row["people"]),
  };
}

function decodePerson(value: unknown): HeraldPerson {
  const row = record(value),
    id = count(row["id"]);
  if (id === null || id < 1) throw new Error("invalid_response");
  return {
    id,
    name: text(row["name"], 200),
    colour: text(row["colour"], 16),
    players: list(row["players"], 64, (item) => text(item, 128)),
  };
}

function theme(value: unknown): Theme {
  return THEMES.find((name) => name === value) ?? "system";
}

export function decodeJukeboxState(value: unknown): JukeboxState {
  const row = record(value);
  return {
    name: text(row["name"], 40),
    controls: list(row["controls"], 16, (item) => text(item, 16)),
    open: flag(row["open"]),
    closed: text(row["closed"], 16),
    status: text(row["status"], 32),
    theme: theme(row["theme"]),
    players: list(row["players"], 64, decodeJukeboxPlayer),
    people: row["people"] === undefined ? [] : list(row["people"], 64, decodePerson),
    cards: list(row["cards"], 5000, decodeCard),
    revision: count(row["revision"]) ?? 0,
  };
}

export function decodePlayersEvent(value: unknown): HeraldPlayersEvent {
  const row = record(value),
    viewers = row["viewers"] === undefined ? 0 : count(row["viewers"]);
  if (viewers === null || viewers < 0) throw new Error("invalid_response");
  return {
    open: flag(row["open"]),
    closed: text(row["closed"], 16),
    status: text(row["status"], 32),
    players: list(row["players"], 64, decodeJukeboxPlayer),
    viewers,
  };
}

/** The jukebox's cards listened to in the last 30 days: most listened first and most
 * recently played first (an older server sends none). */
export function decodePopular(value: unknown): { popular: string[]; recent: string[] } {
  const row = record(value);
  const ids = (field: unknown) => list(field, 5000, (item) => text(item, 64));
  return {
    popular: ids(row["cards"]),
    recent: row["recent"] === undefined ? [] : ids(row["recent"]),
  };
}

// A chapter icon is always one of this server's jukebox icon addresses.
function icon(value: unknown): string {
  if (value === undefined) return "";
  const address = text(value, 320);
  if (address !== "" && !address.startsWith(`${HERALD_API}/icon/`))
    throw new Error("invalid_response");
  return address;
}

function decodeChapter(value: unknown): HeraldChapter {
  const row = record(value);
  return {
    key: text(row["key"], 128),
    title: text(row["title"], 500),
    label: text(row["label"], 32),
    icon: icon(row["icon"]),
  };
}

export function decodeCardDetail(value: unknown): HeraldCardDetail {
  const row = record(value);
  return {
    ...shelfPosition(row["shelf_position"]),
    id: providerCardID(row["id"]),
    title: text(row["title"], 500),
    cover: cover(row["cover"]),
    chapters: list(row["chapters"], 1000, decodeChapter),
  };
}

export type Fetch = (input: string, init?: RequestInit) => Promise<Response>;

async function refusal(response: Response): Promise<JukeboxRefusal> {
  let code = "request_failed";
  try {
    const error = record(await response.json())["error"];
    if (typeof error === "string") code = error;
  } catch {
    /* keep the generic code */
  }
  return new JukeboxRefusal(code, response.status);
}

export class JukeboxClient {
  constructor(
    private readonly secret: string,
    private readonly fetcher: Fetch = (input, init) => fetch(input, init),
  ) {}

  get hasSecret(): boolean {
    return this.secret !== "";
  }

  private async call(path: string, init: RequestInit = {}): Promise<unknown> {
    const headers = new Headers(init.headers);
    headers.set("Authorization", `Bearer ${this.secret}`);
    let response: Response;
    try {
      response = await this.fetcher(HERALD_API + path, {
        ...init,
        headers,
        cache: "no-store",
        credentials: "omit",
      });
    } catch {
      throw new JukeboxRefusal("unreachable", 0);
    }
    if (!response.ok) throw await refusal(response);
    return response.json();
  }

  async state(): Promise<JukeboxState> {
    return decodeJukeboxState(await this.call("/jukebox/state"));
  }
  // Card details stay in memory for the page's life, so a slow kiosk does not fetch the same
  // chapters again; forget() drops them when the parent changes the jukebox.
  private readonly details = new Map<string, Promise<HeraldCardDetail>>();
  private readonly known = new Map<string, HeraldCardDetail>();
  card(id: string): Promise<HeraldCardDetail> {
    let detail = this.details.get(id);
    if (!detail) {
      detail = this.call(`/cards/${encodeURIComponent(id)}`).then(decodeCardDetail);
      detail.then(
        (found) => {
          this.known.set(id, found);
        },
        () => {
          this.details.delete(id);
        },
      );
      this.details.set(id, detail);
    }
    return detail;
  }
  /** A card's details if already in memory, so they show without waiting. */
  cachedCard(id: string): HeraldCardDetail | null {
    return this.known.get(id) ?? null;
  }
  forget(): void {
    this.details.clear();
    this.known.clear();
  }
  /** query is "", "?person=<id>" or "?player=<id>" (jukebox-browse.ts popularQuery). */
  async popular(query: string): Promise<{ popular: string[]; recent: string[] }> {
    return decodePopular(await this.call(`/cards/popular${query}`));
  }

  async command(player: string, request: HeraldCommand): Promise<void> {
    await this.call(`/players/${encodeURIComponent(player)}/commands`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(request),
    });
  }

  /**
   * Reads the event stream until it ends or `signal` aborts. EventSource cannot send a
   * header, so the stream is read with fetch. Resolves "revoked" when the link stopped
   * working, otherwise "ended" (the caller reconnects).
   */
  async events(
    signal: AbortSignal,
    on: { players(event: HeraldPlayersEvent): void; changed(): void },
  ): Promise<"revoked" | "ended"> {
    let response: Response;
    try {
      response = await this.fetcher(`${HERALD_API}/events`, {
        headers: { Authorization: `Bearer ${this.secret}`, Accept: "text/event-stream" },
        cache: "no-store",
        credentials: "omit",
        signal,
      });
    } catch {
      return "ended";
    }
    if (response.status === 401) return "revoked";
    if (!response.ok || !response.body) return "ended";
    // Set by the parser's callback, so not narrowed by the compiler.
    let ending = "ended" as "revoked" | "ended";
    const parser = new EventParser((kind, data) => {
      if (kind === "players") {
        try {
          on.players(decodePlayersEvent(JSON.parse(data)));
        } catch {
          /* a bad event is skipped; the next one catches up */
        }
      } else if (kind === "changed") on.changed();
      else if (kind === "revoked") ending = "revoked";
    });
    const reader = response.body.pipeThrough(new TextDecoderStream()).getReader();
    try {
      for (;;) {
        const { done, value } = await reader.read();
        if (done) break;
        parser.push(value);
        if (ending === "revoked") break;
      }
    } catch {
      /* aborted or dropped */
    } finally {
      reader.cancel().catch(() => undefined);
    }
    return ending;
  }
}

/** Splits a text/event-stream into (event, data) pairs; comments are ignored. */
export class EventParser {
  private buffer = "";
  private kind = "";
  private data: string[] = [];

  constructor(private readonly emit: (kind: string, data: string) => void) {}

  push(chunk: string): void {
    this.buffer += chunk;
    if (this.buffer.length > 1024 * 1024) {
      this.buffer = "";
      this.kind = "";
      this.data = [];
      return;
    }
    let end: number;
    while ((end = this.buffer.search(/\r?\n/)) >= 0) {
      const line = this.buffer.slice(0, end);
      this.buffer = this.buffer.slice(end + (this.buffer[end] === "\r" ? 2 : 1));
      this.line(line);
    }
  }

  private line(line: string): void {
    if (line === "") {
      if (this.data.length > 0) this.emit(this.kind || "message", this.data.join("\n"));
      this.kind = "";
      this.data = [];
      return;
    }
    if (line.startsWith(":")) return;
    const colon = line.indexOf(":");
    const field = colon < 0 ? line : line.slice(0, colon);
    const value = colon < 0 ? "" : line.slice(colon + 1).replace(/^ /, "");
    if (field === "event") this.kind = value;
    else if (field === "data") this.data.push(value);
  }
}

/** A play names the child chosen under Who's listening, so Who listened shows them. */
export function withListener(request: HeraldCommand, person: number | null): HeraldCommand {
  return request.action === "play" && person !== null ? { ...request, person_id: person } : request;
}

/** The playing position now, projected from when the player last reported it. */
export function projectedPosition(player: HeraldPlayer, now: number): number | null {
  if (player.position === null) return null;
  const elapsed =
    player.playback === "playing" && player.position_observed_at > 0
      ? Math.max(0, Math.floor((now - player.position_observed_at) / 1000))
      : 0;
  const position = player.position + elapsed;
  return player.duration !== null ? Math.min(position, player.duration) : position;
}
