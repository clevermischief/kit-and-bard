<script lang="ts">
  import type { PlayerReplay } from "../player-replay.svelte";
  import { m } from "../paraglide/messages.js";

  let { replay }: { replay: PlayerReplay } = $props();
  let message = $derived(
    replay.status === "sending"
      ? m.controls_sending()
      : replay.status === "waiting"
        ? m.controls_waiting()
        : replay.status === "observed"
          ? m.controls_observed()
          : replay.status === "changed"
            ? m.controls_changed()
            : replay.status === "failed"
              ? m.controls_unconfirmed()
              : replay.bookmarkUnavailable
                ? m.player_saved_position_unavailable()
                : "",
  );
</script>

<p class:sr-only={!message} role="status">{message}</p>

<style>
  p {
    color: var(--text-secondary);
    font-size: 0.85rem;
    text-align: center;
  }
</style>
