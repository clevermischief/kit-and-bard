<script lang="ts">
  import type { PlayerView } from "../api/types.gen";
  import type { PlayerCommander } from "../player-commander.svelte";
  import { sleepLeft } from "../player-presentation";
  import { m } from "../paraglide/messages.js";
  import ControlButton from "./ControlButton.svelte";
  import Icon from "./Icon.svelte";
  import PlayerSleepCustom from "./PlayerSleepCustom.svelte";

  // Bedtime's most common job, one tap from the player card.
  let { player, commander }: { player: PlayerView; commander: PlayerCommander } = $props();
  let off = $derived(!commander.enabled("sleep_timer"));
  const pending = (seconds: number) => commander.isPending("sleep_timer", seconds);
  let custom = $state(false);
  let now = $state(Date.now());
  // Counts down between the player's reports, from the same reading as every other place.
  $effect(() => {
    if (player.sleep_timer_active !== true) return;
    const timer = setInterval(() => {
      now = Date.now();
    }, 1000);
    return () => clearInterval(timer);
  });
  let left = $derived(sleepLeft(player, now));
  let summary = $derived(
    player.sleep_timer_active === null
      ? ""
      : !player.sleep_timer_active
        ? m.sleep_inactive()
        : left === null
          ? m.sleep_active()
          : m.sleep_remaining({ minutes: Math.ceil(left / 60) }),
  );
</script>

<div class="sleep" role="group" aria-label={m.sleep_heading()}>
  <p class="label">
    <Icon name="timer" /><span>{m.sleep_heading()}</span>{#if summary}<small>{summary}</small>{/if}
  </p>
  <div class="chips">
    <ControlButton
      label={m.sleep_15()}
      text={m.sleep_15_short()}
      disabled={off}
      pending={pending(900)}
      onactivate={() => void commander.send("sleep_timer", { seconds: 900 })}
    />
    <ControlButton
      label={m.sleep_30()}
      text={m.sleep_30_short()}
      disabled={off}
      pending={pending(1800)}
      onactivate={() => void commander.send("sleep_timer", { seconds: 1800 })}
    />
    <ControlButton
      label={m.sleep_custom()}
      text={m.sleep_custom_short()}
      disabled={off}
      onactivate={() => (custom = !custom)}
    />
    <ControlButton
      label={m.sleep_cancel()}
      text={m.sleep_off_short()}
      disabled={off}
      pending={pending(0)}
      onactivate={() => void commander.send("sleep_timer", { seconds: 0 })}
    />
  </div>
  {#if custom}
    <PlayerSleepCustom {commander} />
  {/if}
</div>

<style>
  .sleep {
    display: grid;
    gap: 0.5rem;
    padding-top: 0.85rem;
    border-top: 1px solid var(--border-subtle);
  }
  .label {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.4rem;
    font-size: 0.9rem;
    font-weight: 600;
  }
  .label :global(svg) {
    color: var(--accent-bard);
  }
  small {
    margin-inline-start: auto;
    font-size: 0.8rem;
    font-weight: 400;
    color: var(--text-secondary);
  }
  .chips {
    display: grid;
    grid-template-columns: repeat(4, minmax(0, 1fr));
    gap: 0.4rem;
  }
  .chips :global(.control-button) {
    padding-inline: 0.3rem;
    white-space: nowrap;
  }
</style>
