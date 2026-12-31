<script lang="ts">
  // The transport row of a player playing a connected service's title that takes commands:
  // the chapter or song before, 30 seconds back, the player's own play or pause, 30
  // seconds on and the chapter or song after. Pause stays the player's own: the service
  // pauses by itself when the player stops listening. Only what the session lists is drawn.
  import type { Snippet } from "svelte";
  import type { PlayerView } from "../api/types.gen";
  import { sessionTakes, type SessionCommander } from "../session-controls.svelte";
  import { m } from "../paraglide/messages.js";
  import ControlButton from "./ControlButton.svelte";

  let {
    player,
    commander,
    children,
  }: { player: PlayerView; commander: SessionCommander; children: Snippet } = $props();
  let takes = $derived((control: "skip" | "previous" | "next") =>
    sessionTakes(player.session, control),
  );
  const failures = {
    not_offered: m.session_control_not_offered,
    unsupported: m.session_control_unsupported,
    not_allowed: m.session_controls_not_allowed,
    unavailable: m.session_control_unavailable,
  };
</script>

<div class="transport" class:continuing={player.playback === "paused"}>
  {#if takes("previous")}<ControlButton
      label={m.session_previous()}
      icon="previous"
      disabled={commander.busy}
      pending={commander.pending === "previous"}
      onactivate={() => void commander.send("previous")}
    />{/if}
  {#if takes("skip")}<ControlButton
      label={m.session_skip_back()}
      icon="back30"
      disabled={commander.busy}
      pending={commander.pending === "skip"}
      onactivate={() => void commander.send("skip", { seconds: -30 })}
    />{/if}
  {@render children()}
  {#if takes("skip")}<ControlButton
      label={m.session_skip_forward()}
      icon="forward30"
      disabled={commander.busy}
      onactivate={() => void commander.send("skip", { seconds: 30 })}
    />{/if}
  {#if takes("next")}<ControlButton
      label={m.session_next()}
      icon="next"
      disabled={commander.busy}
      pending={commander.pending === "next"}
      onactivate={() => void commander.send("next")}
    />{/if}
</div>
{#if commander.failure}<p class="failure" role="status">{failures[commander.failure]()}</p>{/if}

<style>
  .transport {
    display: flex;
    align-items: center;
    justify-content: center;
    gap: 10px;
  }
  .continuing {
    flex-wrap: wrap;
  }
  .failure {
    font-size: 0.875rem;
    color: var(--text-secondary);
    text-align: center;
  }
  @media (max-width: 359px) {
    .transport {
      gap: 4px;
    }
  }
</style>
