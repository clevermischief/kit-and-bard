<script lang="ts">
  // Who Pick for me picks for: Anyone, each child, then each player with a child linked
  // to it (a player means its linked children). Tappable names, not a menu.
  // The Library and the jukebox page share it.
  import type { Listener } from "../api/types.gen";
  import { linkedListeners } from "../pick-rules";
  import { m } from "../paraglide/messages.js";

  type Person = Pick<Listener, "id" | "name" | "players">;
  let {
    listeners,
    players,
    onwho,
  }: {
    listeners: readonly Person[];
    players: readonly { id: string; name: string }[];
    onwho: (who: number[]) => void;
  } = $props();
  let choice = $state("any");
  // Only players with a child linked to them change the picks.
  let linkedPlayers = $derived(
    players.filter((player) => linkedListeners(listeners, player.id).length > 0),
  );
  // A chosen child or player that is no longer offered falls back to anyone.
  let current = $derived(
    (choice.startsWith("l:") && !listeners.some((l) => `l:${l.id}` === choice)) ||
      (choice.startsWith("p:") && !linkedPlayers.some((p) => `p:${p.id}` === choice))
      ? "any"
      : choice,
  );
  $effect(() =>
    onwho(
      current.startsWith("l:")
        ? [Number(current.slice(2))]
        : current.startsWith("p:")
          ? linkedListeners(listeners, current.slice(2))
          : [],
    ),
  );
</script>

{#if listeners.length}
  <div class="for" role="radiogroup" aria-label={m.picks_for()}>
    <span class="label">{m.picks_for()}</span>
    <div class="chips">
      <button
        type="button"
        role="radio"
        aria-checked={current === "any"}
        class:chosen={current === "any"}
        onclick={() => (choice = "any")}
      >
        {m.picks_anyone()}
      </button>
      {#each listeners as listener (listener.id)}<button
          type="button"
          role="radio"
          aria-checked={current === `l:${listener.id}`}
          class:chosen={current === `l:${listener.id}`}
          onclick={() => (choice = `l:${listener.id}`)}
        >
          {listener.name}
        </button>{/each}
      {#each linkedPlayers as player (player.id)}<button
          type="button"
          role="radio"
          class="player"
          aria-checked={current === `p:${player.id}`}
          class:chosen={current === `p:${player.id}`}
          onclick={() => (choice = `p:${player.id}`)}
        >
          {player.name || m.player_unnamed()}
        </button>{/each}
    </div>
  </div>
{/if}

<style>
  .for {
    display: grid;
    gap: 0.4rem;
    margin-bottom: 0.75rem;
  }
  .label {
    font-size: 0.85rem;
    font-weight: 600;
  }
  .chips {
    display: flex;
    flex-wrap: wrap;
    gap: 0.4rem;
  }
  button {
    min-height: var(--hit-target);
    padding: 0.35rem 0.9rem;
    border: 1px solid var(--border-subtle);
    border-radius: 999px;
    background: var(--bg-surface);
    color: var(--text-primary);
    font-size: 0.9rem;
    font-weight: 550;
  }
  .player {
    border-style: dashed;
  }
  .chosen {
    border-style: solid;
    border-color: var(--accent-kit);
    background: color-mix(in srgb, var(--accent-kit) 12%, var(--bg-surface));
    box-shadow: inset 0 0 0 1px var(--accent-kit);
  }
</style>
