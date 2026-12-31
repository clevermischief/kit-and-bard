<script lang="ts">
  // The speed of a connected service's title on a player, shown while its session
  // takes one. The choices are the server's: those the service's player offered at the last
  // change, or the usual ones before it has said. A speed is sent only when a parent picks one.
  import type { PlayerView } from "../api/types.gen";
  import type { SessionCommander } from "../session-controls.svelte";
  import { sessionRate } from "../player-session";
  import { m } from "../paraglide/messages.js";

  let { player, commander }: { player: PlayerView; commander: SessionCommander } = $props();
  const id = $props.id();
  let session = $derived(player.session);
  const words = (rate: number) =>
    m.session_speed_choice({ rate: String(Math.round(rate * 100) / 100) });
  function pick(event: Event) {
    const rate = Number((event.currentTarget as HTMLSelectElement).value);
    if (Number.isFinite(rate) && rate !== session?.rate) void commander.send("rate", { rate });
  }
</script>

{#if session && session.rates.length > 0}
  <div class="speed">
    <label for={id}>{m.session_speed()}</label>
    <select
      {id}
      value={sessionRate(session)}
      disabled={commander.busy}
      aria-busy={commander.pending === "rate"}
      onchange={pick}
    >
      {#each session.rates as rate (rate)}<option value={String(Math.round(rate * 100) / 100)}>
          {words(rate)}
        </option>{/each}
    </select>
  </div>
{/if}

<style>
  .speed {
    display: flex;
    align-items: center;
    justify-content: center;
    gap: 0.6rem;
    font-size: 0.875rem;
    color: var(--text-secondary);
  }
  select {
    min-height: var(--hit-target);
    padding: 0 0.6rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-sm);
    background: var(--bg-surface);
    color: var(--text-primary);
    font: inherit;
  }
</style>
