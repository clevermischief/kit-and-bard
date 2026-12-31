import type {
  PlayerCommandRequest,
  PlayerCommandReceipt,
  PlayerNavigationReceipt,
  PlayerView,
} from "./api/types.gen";
import { isNavigation, navigationEnabled, navigationObserved } from "./player-navigation";
import type { NavigationAction, NavigationFacts } from "./player-navigation";
import { record } from "./api";

export type ControlAction =
  | "pause"
  | "resume"
  | "stop"
  | "volume_up"
  | "volume_down"
  | "volume_set"
  | "refresh"
  | "sleep_timer"
  | "night_light"
  | NavigationAction;
export type ControlParameters = Pick<PlayerCommandRequest, "seconds" | "color" | "level">;
export type CommandFailure =
  "changed" | "unavailable" | "unconfirmed" | "unresponsive" | "navigation_unavailable";

export class PlayerCommandError extends Error {
  constructor(readonly kind: CommandFailure) {
    super(kind);
  }
}

export interface PendingControl {
  id: number;
  action: ControlAction;
  revision: string;
  observedAt: number;
  targetStep: number | null;
  seconds: number | null;
  sleepObservedAt: number;
  navigation: PlayerNavigationReceipt | null;
  positionAt: number;
}

/** What the control rules read of a player. The jukebox page fills the same fields from its own
 * player data, so each button there is enabled by exactly these rules. */
export type ControlFacts = NavigationFacts &
  Pick<
    PlayerView,
    "volume_step" | "volume_max" | "can_control_light" | "model" | "playback" | "can_refresh"
  >;

/** Whether a card can be started on the player now (the card's own Play and the jukebox's covers). */
export function cardStartEnabled(
  player: Pick<PlayerView, "connection" | "control_revision" | "can_start_card">,
): boolean {
  return player.connection === "online" && player.control_revision !== "" && player.can_start_card;
}

export function controlEnabled(player: ControlFacts, action: ControlAction): boolean {
  if (isNavigation(action)) return navigationEnabled(player, action);
  if (action === "refresh") return player.can_refresh;
  if (player.connection !== "online" || !player.control_revision) return false;
  // The player holds the step at its day or night limit, so a step past it would never arrive.
  if (action === "volume_up")
    return player.volume_step !== null && player.volume_step < (player.volume_max ?? 16);
  if (action === "volume_down") return player.volume_step !== null && player.volume_step > 0;
  if (action === "volume_set") return player.volume_step !== null;
  if (action === "night_light") return player.can_control_light && player.model === "v3";
  if (!player.can_control_playback) return false;
  if (action === "sleep_timer") return true;
  return playbackEnabled(player, action);
}

function playbackEnabled(player: Pick<PlayerView, "playback">, action: ControlAction): boolean {
  if (action === "pause") return player.playback === "playing" || player.playback === "unknown";
  if (action === "resume") return player.playback === "paused" || player.playback === "unknown";
  return player.playback !== "stopped";
}

export function pendingControl(
  player: PlayerView,
  action: ControlAction,
  id: number,
  parameters: ControlParameters = {},
): PendingControl {
  let targetStep = player.volume_step;
  if (targetStep !== null && action === "volume_up") targetStep++;
  if (targetStep !== null && action === "volume_down") targetStep--;
  if (action === "volume_set") targetStep = parameters.level ?? null;
  return {
    id,
    action,
    revision: player.control_revision,
    observedAt: player.observed_at,
    targetStep,
    seconds: parameters.seconds ?? null,
    sleepObservedAt: player.sleep_timer_observed_at,
    navigation: null,
    positionAt: player.position_observed_at ?? 0,
  };
}

// A broker receipt/ACK is not passed here. Only a fresh projected observation
// can satisfy the requested state; metadata/unchanged guards cannot confirm it.
export function controlObserved(player: PlayerView, pending: PendingControl): boolean {
  if (
    player.connection !== "online" ||
    !player.control_revision ||
    player.control_revision === pending.revision
  )
    return false;
  if (isNavigation(pending.action))
    return navigationObserved(player, pending.navigation, pending.positionAt);
  if (pending.action === "refresh") return player.observed_at > pending.observedAt;
  if (pending.action === "pause") return player.playback === "paused";
  if (pending.action === "resume") return player.playback === "playing";
  if (pending.action === "stop") return player.playback === "stopped";
  if (pending.action === "night_light") return false; // Colour is not reported by the player.
  if (pending.action === "sleep_timer") return sleepObserved(player, pending);
  // Later taps can overtake this one before the player reports, so reaching or passing the target counts.
  if (player.volume_step === null || pending.targetStep === null) return false;
  if (pending.action === "volume_set") return player.volume_step === pending.targetStep;
  return pending.action === "volume_up"
    ? player.volume_step >= pending.targetStep
    : player.volume_step <= pending.targetStep;
}

function sleepObserved(player: PlayerView, pending: PendingControl): boolean {
  if (player.sleep_timer_observed_at <= pending.sleepObservedAt || pending.seconds === null)
    return false;
  if (pending.seconds === 0) return player.sleep_timer_active === false;
  return (
    player.sleep_timer_active === true &&
    player.sleep_timer_seconds !== null &&
    player.sleep_timer_seconds <= pending.seconds &&
    player.sleep_timer_seconds >= Math.max(0, pending.seconds - 12)
  );
}

export async function sendPlayerControl(
  player: PlayerView,
  action: ControlAction,
  signal: AbortSignal,
  parameters: ControlParameters = {},
): Promise<PlayerCommandReceipt> {
  const body: PlayerCommandRequest = {
    ...parameters,
    action,
    control_revision: player.control_revision,
  };
  const response = await fetch(`/api/v1/players/${encodeURIComponent(player.id)}/commands`, {
    method: "POST",
    credentials: "same-origin",
    cache: "no-store",
    signal,
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
  });
  if (!response.ok) {
    if (response.status === 409) throw new PlayerCommandError("changed");
    if (response.status === 404) throw new PlayerCommandError("unavailable");
    throw new PlayerCommandError("unconfirmed");
  }
  const value: unknown = await response.json();
  if (record(value)["status"] !== "sent") throw new PlayerCommandError("unconfirmed");
  return { status: "sent" };
}
