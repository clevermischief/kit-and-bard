<script lang="ts">
  // Picks which player the jukebox plays on: a picture of each player in its own shell colour,
  // so a child finds "the purple one" without reading. An asleep player shows a moon. Nothing
  // is chosen when the page opens; tapping the chosen player again lets it go. Its
  // battery shows beside the drawing. In columns they stand in one column.
  import type { HeraldPlayer } from "../api/types.gen";
  import { decodeShellColour, shellPaint } from "../player-colours";
  import { m } from "../paraglide/messages.js";
  import BatteryGauge from "./BatteryGauge.svelte";
  import Icon from "./Icon.svelte";
  import PlayerHardware from "./PlayerHardware.svelte";

  let {
    players,
    chosen,
    vertical = false,
    onchoose,
  }: {
    players: HeraldPlayer[];
    chosen: string;
    vertical?: boolean;
    onchoose: (id: string) => void;
  } = $props();

  function paint(colour: string): string {
    try {
      return shellPaint(colour);
    } catch {
      return shellPaint("white");
    }
  }
  function jacket(colour: string): boolean {
    try {
      return decodeShellColour(colour) !== "white";
    } catch {
      return false;
    }
  }
</script>

<div class="players" class:vertical role="group" aria-label={m.jukebox_page_players()}>
  {#each players as p (p.id)}
    <button
      type="button"
      aria-pressed={p.id === chosen}
      class:asleep={!p.online}
      class:playing={p.playback === "playing"}
      aria-label={p.online ? p.name : m.jukebox_page_player_asleep({ name: p.name })}
      style={`--player-shell:${paint(p.shell_colour)}`}
      onclick={() => onchoose(p.id)}
    >
      <span class="art">
        <span class="drawing">
          <PlayerHardware
            mini={p.model === "mini" || p.model === "minie"}
            jacket={jacket(p.shell_colour)}
          />
          {#if !p.online}<span class="badge">
              <Icon name="moon" size="1.1rem" />
            </span>{:else if p.playback === "playing"}<span class="badge on">
              <Icon name="music" size="1.1rem" />
            </span>{/if}
        </span>
        {#if p.battery !== null}<span class="battery">
            <BatteryGauge battery={p.battery} charging={p.charging} compact />
          </span>{/if}
      </span>
      <span class="name">{p.name}</span>
    </button>
  {/each}
</div>

<style>
  .players {
    display: flex;
    flex-wrap: wrap;
    gap: 0.5rem;
    min-width: 0;
  }
  button {
    flex: none;
    display: grid;
    justify-items: center;
    gap: 0.25rem;
    width: 7.25rem;
    padding: 0.45rem 0.35rem 0.4rem;
    border: 3px solid transparent;
    border-radius: var(--radius-lg);
    background: var(--bg-surface);
    color: var(--text-primary);
    cursor: pointer;
    touch-action: manipulation;
  }
  button[aria-pressed="true"] {
    border-color: var(--accent-kit);
    background: color-mix(in srgb, var(--accent-kit) 12%, var(--bg-surface));
  }
  button:focus-visible {
    outline: 3px solid var(--accent-bard);
    outline-offset: 2px;
  }
  .art {
    display: flex;
    align-items: flex-end;
    justify-content: center;
    gap: 0.35rem;
  }
  .drawing {
    position: relative;
    display: block;
    width: 3.6rem;
    aspect-ratio: 176 / 208;
  }
  .battery {
    display: flex;
    padding-bottom: 0.15rem;
  }
  .battery :global(.gauge) {
    flex-direction: column-reverse;
    align-items: center;
    gap: 0.15rem;
  }
  .battery :global(.reading) {
    min-width: 0;
  }
  .asleep .drawing {
    opacity: 0.45;
    filter: grayscale(0.6);
  }
  .badge {
    position: absolute;
    right: -0.4rem;
    top: -0.4rem;
    display: grid;
    place-items: center;
    width: 1.9rem;
    height: 1.9rem;
    border-radius: 50%;
    background: var(--bg-surface-raised);
    color: var(--text-secondary);
    box-shadow: 0 1px 4px var(--shell-shadow);
  }
  .badge.on {
    background: var(--accent-kit);
    color: var(--text-on-accent);
  }
  .name {
    font-weight: 600;
    font-size: 0.9rem;
    line-height: 1.2;
    text-align: center;
    overflow-wrap: anywhere;
  }
  /* A wide screen, such as a wall tablet: a third larger, easier to see across a room. */
  @media (min-width: 60.01rem) {
    button {
      width: 8.3rem;
    }
    .drawing {
      width: 4.25rem;
    }
    .name {
      font-size: 1rem;
    }
  }
  .players.vertical {
    flex-direction: column;
    flex-wrap: nowrap;
  }
  .vertical button {
    width: 100%;
  }
  /* A short screen, such as a 7-inch panel: smaller pictures, so four players still fit. */
  @media (max-height: 45rem) {
    .players.vertical {
      gap: 0.35rem;
    }
    .vertical button {
      padding: 0.25rem 0.3rem;
      gap: 0.1rem;
    }
    .vertical .drawing {
      width: 2.6rem;
    }
    .vertical .name {
      font-size: 0.85rem;
    }
  }
  /* A phone keeps every player on one row, so the cards keep room below. */
  @media (max-width: 40rem) {
    .players {
      flex-wrap: nowrap;
      gap: 0.35rem;
    }
    button {
      flex: 1 1 0;
      min-width: 0;
      width: auto;
      padding: 0.3rem 0.2rem;
      border-width: 2px;
    }
    .drawing {
      width: 2.2rem;
    }
    .battery {
      display: none;
    }
    .badge {
      width: 1.4rem;
      height: 1.4rem;
      right: -0.5rem;
      top: -0.3rem;
    }
    .name {
      font-size: 0.75rem;
    }
  }
</style>
