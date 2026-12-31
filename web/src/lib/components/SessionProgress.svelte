<script lang="ts">
  import type { PlayerSession } from "../api/types.gen";
  import { durationText } from "../format";
  import { sessionClock, type SessionClock } from "../player-session";
  import { m } from "../paraglide/messages.js";

  let { session }: { session: PlayerSession } = $props();
  let now = $state(Date.now());
  $effect(() => {
    if (session.paused) return;
    now = Date.now();
    const timer = setInterval(() => (now = Date.now()), 1000);
    return () => clearInterval(timer);
  });
  let part = $derived(sessionClock(session, "part", now));
  let item = $derived(sessionClock(session, "item", now));
  const time = (seconds: number) => durationText(seconds, "runtime");
</script>

{#snippet clock(label: string, value: SessionClock)}
  <div class="clock">
    <strong>{label}</strong>
    {#if value.length > 0}
      {@const place = m.player_session_whole({
        position: time(value.position),
        length: time(value.length),
      })}
      <span class="left">
        {m.player_session_left({ time: time(value.length - value.position) })}
      </span>
      <progress max={value.length} value={value.position} aria-label={label} aria-valuetext={place}
      ></progress>
      <span class="place">{place}</span>
    {:else}
      <span>{m.player_session_at({ position: time(value.position) })}</span>
    {/if}
  </div>
{/snippet}

<div class="session-progress">
  {#if part}{@render clock(session.part_title || m.player_session_progress(), part)}{/if}
  {#if item}{@render clock(m.player_session_title(), item)}{/if}
</div>

<style>
  .session-progress {
    display: grid;
    gap: 0.65rem;
    min-width: 0;
    font-variant-numeric: tabular-nums;
  }
  .clock {
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    justify-content: space-between;
    gap: 0.25rem 0.5rem;
    min-width: 0;
    font-size: 0.875rem;
  }
  strong {
    font-weight: 650;
    overflow-wrap: anywhere;
  }
  .left {
    color: var(--text-primary);
  }
  progress {
    width: 100%;
    height: 6px;
    accent-color: var(--accent-kit);
  }
  .place {
    font-size: var(--font-size-min);
    color: var(--text-secondary);
  }
</style>
