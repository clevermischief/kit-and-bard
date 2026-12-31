// Synthetic battery timeline fixtures for demo.kitandbard.com.
import type { BatterySample } from "../api/types.gen";

const HOUR_MS = 3_600_000;

export function createDemoBatterySamples(playerId: string, now: number): BatterySample[] {
  const out: BatterySample[] = [];
  for (let i = 12; i >= 0; i--) {
    const at = now - i * 3 * HOUR_MS;
    const charging = playerId === "demo-reading-nook" && i <= 2;
    const base = playerId === "demo-bedtime-mini" ? 45 : 92;
    const level = charging ? Math.min(86, 56 + (2 - i) * 15) : Math.max(18, base - (12 - i) * 3);
    out.push({
      player_id: playerId,
      session_id: "demo-session",
      at,
      battery: level,
      charging,
      volume: 6,
      battery_at: at,
      charging_at: at,
      volume_at: at,
      card_id: i % 3 === 0 ? "demoPine" : "",
      card_title: i % 3 === 0 ? "The Whispering Pine" : "",
      playback: i % 3 === 0 ? "playing" : "stopped",
      card_at: at,
      playback_at: at,
      gap_before: false,
      conditions: {
        day_mode: i % 4 !== 0,
        streaming: false,
        sleep_timer: false,
        headphones: playerId === "demo-backpack-mini",
        bluetooth: false,
        nightlight: playerId === "demo-reading-nook" && i % 4 === 0,
        day_bright: 70,
        night_bright: 20,
        dim_timeout: 30,
        shutdown_timeout: 600,
        conditions_at: at,
      },
    });
  }
  return out;
}
