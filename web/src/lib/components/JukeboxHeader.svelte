<script lang="ts">
  // The top of the jukebox page: its players to choose from, who is listening
  // beside them, the page's look, Clear all to start again from a blank page, and, quietly in
  // the corner, how many screens have it open. In columns its parts take their own
  // places in the page: the players down the left, the rest below them and above the card.
  import type { HeraldPerson, HeraldPlayer } from "../api/types.gen";
  import { m } from "../paraglide/messages.js";
  import Icon from "./Icon.svelte";
  import JukeboxPlayers from "./JukeboxPlayers.svelte";
  import JukeboxWho from "./JukeboxWho.svelte";

  let {
    columns = false,
    players,
    chosen,
    people,
    person,
    viewers,
    onchoose,
    onperson,
    onclear,
    onlook,
  }: {
    columns?: boolean;
    players: HeraldPlayer[];
    chosen: string;
    people: HeraldPerson[];
    person: number | null;
    viewers: number;
    onchoose: (id: string) => void;
    onperson: (id: number) => void;
    onclear: () => void;
    onlook: () => void;
  } = $props();
</script>

<header class="top" class:columns>
  <div class="players-wrap">
    {#if players.length > 0}<JukeboxPlayers {players} {chosen} {onchoose} vertical={columns} />{/if}
  </div>
  <div class="who-wrap"><JukeboxWho {people} chosen={person} onchoose={onperson} /></div>
  <div class="side">
    {#if viewers > 0}<span
        class="viewers"
        title={m.jukebox_page_viewers({ count: String(viewers) })}
      >
        <Icon name="eye" size="0.95rem" /><span aria-hidden="true">{viewers}</span><span
          class="hidden"
        >
          {m.jukebox_page_viewers({ count: String(viewers) })}
        </span>
      </span>{/if}
    <div class="actions">
      <button
        type="button"
        class="look"
        aria-label={m.theme_label()}
        title={m.theme_label()}
        onclick={onlook}
      >
        <Icon name="moon" size="1.2rem" />
      </button>
      <button type="button" class="clear" aria-label={m.jukebox_page_clear()} onclick={onclear}>
        <Icon name="close" size="1.2rem" /><span class="word">{m.jukebox_page_clear()}</span>
      </button>
    </div>
  </div>
</header>

<style>
  .top {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr) auto;
    grid-template-areas: "players who side";
    align-items: start;
    gap: 0.75rem;
  }
  .who-wrap {
    grid-area: who;
    align-self: center;
    min-width: 0;
  }
  /* Beside the players the question sits above the names, so they keep to one row. */
  @media (min-width: 60.01rem) {
    .who-wrap :global(.label) {
      flex-basis: 100%;
      font-size: 0.85rem;
    }
  }
  .side {
    grid-area: side;
  }
  /* ?shift=N in the address moves the players right (pageShift). */
  .players-wrap {
    grid-area: players;
    min-width: 0;
    margin-inline-start: var(--players-shift, 0px);
  }
  .side {
    display: grid;
    justify-items: end;
    gap: 0.4rem;
    flex: none;
  }
  .viewers {
    display: inline-flex;
    align-items: center;
    gap: 0.25rem;
    color: var(--text-secondary);
    font-size: 0.8rem;
    font-variant-numeric: tabular-nums;
    opacity: 0.75;
  }
  .hidden {
    position: absolute;
    width: 1px;
    height: 1px;
    overflow: hidden;
    clip-path: inset(50%);
    white-space: nowrap;
  }
  .actions {
    display: flex;
    gap: 0.4rem;
  }
  .look {
    display: grid;
    place-items: center;
    width: var(--hit-target);
    height: var(--hit-target);
    border: 1px solid var(--border-subtle);
    border-radius: 50%;
    background: var(--bg-surface);
    color: var(--text-secondary);
    cursor: pointer;
  }
  .look:focus-visible {
    outline: 3px solid var(--accent-bard);
    outline-offset: 2px;
  }
  .clear {
    display: inline-flex;
    align-items: center;
    gap: 0.35rem;
    min-height: var(--hit-target);
    padding: 0.35rem 0.9rem;
    border: 1px solid var(--border-subtle);
    border-radius: 999px;
    background: var(--bg-surface);
    color: var(--text-primary);
    font-size: 0.95rem;
    font-weight: 600;
    cursor: pointer;
    touch-action: manipulation;
  }
  .clear:focus-visible {
    outline: 3px solid var(--accent-bard);
    outline-offset: 2px;
  }
  .top.columns {
    display: contents;
  }
  /* In columns ?shift=N moves the players down instead, clear of a corner button above them. */
  .columns .players-wrap {
    margin-inline-start: 0;
    margin-block-start: var(--players-shift, 0px);
    min-height: 0;
    overflow-y: auto;
    scrollbar-width: none;
    padding: 0.15rem;
  }
  .columns .side {
    align-self: end;
    justify-items: center;
  }
  /* Below a wide screen, who is listening gets its own row under the players. */
  @media (max-width: 60rem) {
    .top {
      grid-template-columns: minmax(0, 1fr) auto;
      grid-template-areas: "players side" "who who";
      row-gap: 0.6rem;
    }
  }
  @media (max-width: 40rem) {
    .top {
      gap: 0.4rem;
    }
    .actions {
      flex-direction: column;
    }
    .players-wrap {
      flex: 1;
      min-width: 0;
    }
    .clear {
      width: var(--hit-target);
      padding: 0;
      justify-content: center;
    }
    .word {
      display: none;
    }
  }
</style>
