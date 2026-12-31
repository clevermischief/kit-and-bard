<script lang="ts">
  import type { Listener, PlayerView } from "../api/types.gen";
  import { m } from "../paraglide/messages.js";

  let {
    value,
    players,
    listeners,
    onchange,
  }: {
    value: string;
    players: PlayerView[];
    listeners: Listener[];
    onchange: (scope: string) => void;
  } = $props();
</script>

<label>
  {m.stats_scope()}
  <select {value} onchange={(event) => onchange(event.currentTarget.value)}>
    <option value="">{m.stats_everyone()}</option>
    {#if players.length}<optgroup label={m.stats_scope_players()}>
        {#each players as player (player.id)}
          <option value={`player:${player.id}`}>{player.name}</option>
        {/each}
      </optgroup>{/if}
    {#if listeners.length}<optgroup label={m.stats_scope_listeners()}>
        {#each listeners as listener (listener.id)}
          <option value={`listener:${listener.id}`}>{listener.name}</option>
        {/each}
      </optgroup>{/if}
  </select>
</label>

<style>
  label {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.35rem 0.75rem;
    font-size: 0.9rem;
    font-weight: 600;
  }
  select {
    min-width: 0;
    max-width: 100%;
    min-height: var(--hit-target);
    padding: 0.5rem 0.7rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
    background: var(--bg-surface);
    color: var(--text-primary);
    font-weight: 400;
  }
</style>
