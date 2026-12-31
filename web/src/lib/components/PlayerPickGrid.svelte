<script lang="ts">
  import type { PlayerView } from "../api/types.gen";
  import { shellPaint } from "../player-colours";
  import { m } from "../paraglide/messages.js";

  // A compact grid of players to play a card on: tap to tick one or more.
  // The shell colour tells them apart; a small light says whether each is on (green) or off.
  let {
    players,
    selected,
    disabled = false,
    label,
    ontoggle,
  }: {
    players: PlayerView[];
    selected: readonly string[];
    disabled?: boolean;
    label: string;
    ontoggle: (id: string) => void;
  } = $props();
</script>

<div class="grid" role="group" aria-label={label}>
  {#each players as player (player.id)}
    {@const online = player.connection === "online"}
    {@const ticked = selected.includes(player.id)}
    <button
      type="button"
      aria-pressed={ticked}
      class:ticked
      disabled={disabled || !online}
      title={online
        ? player.playback === "playing" && player.card_title
          ? m.card_player_playing({ title: player.card_title })
          : m.player_online()
        : m.player_offline()}
      style={`--chip-shell:${shellPaint(player.shell_colour)}`}
      onclick={() => ontoggle(player.id)}
    >
      <span class="shell" aria-hidden="true"></span>
      <span class="name">{player.name || m.player_unnamed()}</span>
      <span class="light" class:on={online} aria-hidden="true"></span>
      <span class="sr-only">{online ? m.player_online() : m.player_offline()}</span>
    </button>
  {/each}
</div>

<style>
  .grid {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(9.5rem, 1fr));
    gap: 0.4rem;
  }
  button {
    position: relative;
    display: flex;
    align-items: center;
    gap: 0.45rem;
    min-height: var(--hit-target);
    padding: 0.35rem 0.6rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
    background: var(--bg-surface);
    color: var(--text-primary);
    font-size: 0.875rem;
    font-weight: 550;
    text-align: start;
  }
  button:disabled {
    opacity: 0.55;
  }
  .ticked {
    border-color: var(--accent-kit);
    background: color-mix(in srgb, var(--accent-kit) 12%, var(--bg-surface));
    box-shadow: inset 0 0 0 1px var(--accent-kit);
  }
  .shell {
    flex: none;
    width: 0.9rem;
    height: 0.9rem;
    border-radius: 50%;
    background: var(--chip-shell);
    border: 1px solid var(--shell-outline);
  }
  .name {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .light {
    flex: none;
    width: 0.55rem;
    height: 0.55rem;
    border-radius: 50%;
    background: var(--text-secondary);
    opacity: 0.6;
  }
  .light.on {
    background: var(--status-ok);
    opacity: 1;
  }
  .sr-only {
    position: absolute;
    width: 1px;
    height: 1px;
    overflow: hidden;
    clip-path: inset(50%);
    white-space: nowrap;
  }
  @media (max-width: 639px) {
    .grid {
      grid-template-columns: 1fr 1fr;
    }
  }
</style>
