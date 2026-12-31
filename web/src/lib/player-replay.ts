import type { PlayerView } from "./api/types.gen";
import { cardStartEnabled } from "./player-controls";

// An explicit stop or a report with no active card allows a new start.
// An unknown playback status alone can also mean a stream is still playing.
export function playerReplayCard(player: PlayerView): string {
  if (!cardStartEnabled(player) || player.card_presence === "alarm") return "";
  const idle =
    player.playback === "stopped" ||
    (player.playback === "unknown" &&
      player.card_presence === "none" &&
      !player.active_card_id &&
      !player.display_card_id);
  return idle ? (player.last_card_id ?? "") : "";
}
