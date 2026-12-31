import type { HeraldPlayersEvent } from "../api/types.gen";
import type { JukeboxClient } from "../jukebox-client";
import { m } from "../paraglide/messages.js";

const refusals: Record<string, () => string> = {
  key_paused: m.jukebox_page_paused,
  key_closed: m.jukebox_page_closed,
  player_asleep: m.jukebox_page_refused_asleep,
  control_off: m.jukebox_page_refused_control,
  rate_limited: m.jukebox_page_refused_fast,
  nothing_playing: m.jukebox_page_refused_nothing,
  card_not_allowed: m.jukebox_page_refused_card,
  chapter_unavailable: m.jukebox_page_refused_card,
  unreachable: m.jukebox_page_unreachable,
  choose_player: m.jukebox_page_choose_first,
};

const noticeIcons: Record<string, "timer" | "moon" | "speaker"> = {
  rate_limited: "timer",
  player_asleep: "moon",
  key_paused: "moon",
  key_closed: "moon",
  choose_player: "speaker",
};

export function refusalText(code: string): string {
  return (refusals[code] ?? m.jukebox_page_refused_failed)();
}

export function noticeIcon(code: string): "timer" | "moon" | "speaker" | "alert" {
  return noticeIcons[code] ?? "alert";
}

export interface StreamHandlers {
  onPlayers: (event: HeraldPlayersEvent) => void;
  onChanged: () => void;
  onRevoked: () => void;
  reload: () => Promise<boolean>;
  isRevoked: () => boolean;
}

// Live changes: the stream ends when the server restarts or the network drops; the page
// then reads the state again and listens again, waiting a little longer each time.
export async function runJukeboxStream(
  client: JukeboxClient,
  signal: AbortSignal,
  handlers: StreamHandlers,
): Promise<void> {
  let wait = 2000;
  while (!signal.aborted) {
    const ended = await client.events(signal, {
      players: (event) => {
        handlers.onPlayers(event);
        wait = 2000;
      },
      changed: () => {
        client.forget();
        handlers.onChanged();
      },
    });
    if (ended === "revoked") {
      handlers.onRevoked();
      return;
    }
    if (signal.aborted) return;
    await new Promise((resolve) => setTimeout(resolve, wait));
    wait = Math.min(wait * 2, 30000);
    if (!(await handlers.reload()) && handlers.isRevoked()) return;
  }
}
