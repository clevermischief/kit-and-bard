// Commands to the title a connected service is playing on a player: 30 seconds back
// or on, the chapter or song before or after, and a speed. Kit & Bard's server sends each to
// the session on the player's tile, and only one the session lists now. The answer carries
// no place: the tile shows where the title went once the server has read the service again.
import type {
  PlayerSession,
  PlayerView,
  SessionControlReceipt,
  SessionControlRequest,
} from "./api/types.gen";

export type SessionControl = "skip" | "previous" | "next" | "rate";
export type SessionFailure = "not_offered" | "unsupported" | "not_allowed" | "unavailable";

export class SessionControlError extends Error {
  constructor(readonly failure: SessionFailure) {
    super(failure);
  }
}

/** Whether the session on a player takes a command now. */
export function sessionTakes(
  session: PlayerSession | null | undefined,
  control: SessionControl,
): boolean {
  return session?.controls.includes(control) ?? false;
}

/** Whether a player's transport row is the service's: it moves the title, not the player's track. */
export function serviceTransport(player: PlayerView): boolean {
  return (
    player.connection === "online" &&
    ["skip", "previous", "next"].some((control) =>
      sessionTakes(player.session, control as SessionControl),
    )
  );
}

function failureOf(status: number, code: unknown): SessionFailure {
  if (status === 422) return "unsupported";
  if (code === "session_controls_not_allowed") return "not_allowed";
  if (status === 409) return "not_offered";
  return "unavailable";
}

export async function sendSessionControl(
  player: string,
  control: SessionControl,
  body: SessionControlRequest,
  signal: AbortSignal | null = null,
): Promise<SessionControlReceipt> {
  const response = await fetch(`/api/v1/players/${encodeURIComponent(player)}/session/${control}`, {
    method: "POST",
    credentials: "same-origin",
    cache: "no-store",
    signal,
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
  });
  const value: unknown = await response.json().catch(() => null);
  const row = value !== null && typeof value === "object" ? (value as Record<string, unknown>) : {};
  if (!response.ok) throw new SessionControlError(failureOf(response.status, row["error"]));
  if (row["status"] !== "done") throw new SessionControlError("unavailable");
  const rate = row["rate"];
  return typeof rate === "number" && Number.isFinite(rate)
    ? { status: "done", rate }
    : { status: "done" };
}

/** One player's commands to its session: one at a time, with what came of the last. */
export class SessionCommander {
  pending = $state<SessionControl | "">("");
  failure = $state<SessionFailure | "">("");
  #player: () => PlayerView;

  constructor(player: () => PlayerView) {
    this.#player = player;
  }

  get busy(): boolean {
    return this.pending !== "";
  }

  async send(control: SessionControl, body: SessionControlRequest = {}): Promise<void> {
    const player = this.#player();
    if (this.busy || !sessionTakes(player.session, control)) return;
    this.pending = control;
    this.failure = "";
    try {
      await sendSessionControl(player.id, control, body);
    } catch (error) {
      this.failure = error instanceof SessionControlError ? error.failure : "unavailable";
    } finally {
      this.pending = "";
    }
  }
}
