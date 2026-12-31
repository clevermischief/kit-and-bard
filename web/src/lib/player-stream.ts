import type { PlayerList, RoutineEvent } from "./api/types.gen";
import { decodePlayers } from "./players";
import { decodeRoutineEvent } from "./routines";

type Stream = Pick<EventTarget, "addEventListener" | "removeEventListener"> & { close(): void };

// EventSource owns Last-Event-ID and reconnects. Closing the subscription also
// removes listeners so queued callbacks cannot update an unmounted dashboard.
// routine hears routine run changes; a malformed one is ignored, not a disconnect.
export function watchPlayers(
  snapshot: (fleet: PlayerList) => void,
  disconnected: () => void,
  create: () => Stream = () => new EventSource("/api/v1/events"),
  routine?: (event: RoutineEvent) => void,
): () => void {
  const stream = create();
  let closed = false;
  const receive: EventListener = (event) => {
    if (closed) return;
    try {
      if (
        !(event instanceof MessageEvent) ||
        typeof event.data !== "string" ||
        event.data.length > 512 * 1024
      ) {
        throw new Error("invalid_response");
      }
      const value: unknown = JSON.parse(event.data);
      snapshot(decodePlayers(value));
    } catch {
      disconnected();
    }
  };
  const failed: EventListener = () => {
    if (!closed) disconnected();
  };
  const changed: EventListener = (event) => {
    if (
      closed ||
      !routine ||
      !(event instanceof MessageEvent) ||
      typeof event.data !== "string" ||
      event.data.length > 4096
    )
      return;
    try {
      routine(decodeRoutineEvent(JSON.parse(event.data)));
    } catch {
      /* a notice only; the next read catches up */
    }
  };
  stream.addEventListener("snapshot", receive);
  stream.addEventListener("routine", changed);
  stream.addEventListener("error", failed);
  stream.addEventListener("server-restarting", failed);
  return () => {
    closed = true;
    stream.removeEventListener("snapshot", receive);
    stream.removeEventListener("routine", changed);
    stream.removeEventListener("error", failed);
    stream.removeEventListener("server-restarting", failed);
    stream.close();
  };
}
