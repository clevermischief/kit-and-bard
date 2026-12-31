<script lang="ts">
  import type { PlayerView } from "../api/types.gen";
  import type { PlayerCommander } from "../player-commander.svelte";
  import type { PlayerReplay } from "../player-replay.svelte";
  import { m } from "../paraglide/messages.js";
  import ControlButton from "./ControlButton.svelte";

  let {
    player,
    commander,
    replay,
    compact = false,
  }: {
    player: PlayerView;
    commander: PlayerCommander;
    replay: PlayerReplay;
    compact?: boolean;
  } = $props();
  let action: "resume" | "pause" = $derived(player.playback === "paused" ? "resume" : "pause");
  let live = $derived(
    player.playback === "paused" ||
      player.playback === "playing" ||
      (!compact && player.playback === "unknown" && player.can_control_playback),
  );
  let label = $derived(action === "resume" ? m.player_continue() : m.controls_pause());
  let replayLabel = $derived(replay.point ? m.bookmark_continue() : m.activity_play_again());
</script>

{#if live && player.can_control_playback}
  <ControlButton
    {label}
    text={action === "resume" ? label : ""}
    {...action === "pause" ? { icon: "pause" as const } : {}}
    primary
    large={!compact && action === "pause"}
    disabled={!commander.enabled(action) || replay.pending}
    pending={commander.isPending(action)}
    onactivate={() => void commander.send(action)}
  />
{:else if replay.card}
  <ControlButton
    label={replayLabel}
    text={replayLabel}
    primary
    disabled={commander.locked}
    pending={replay.pending || replay.loading}
    onactivate={() => void replay.play()}
  />
{/if}
