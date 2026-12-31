<script lang="ts">
  // The jukebox's browsing bar: Pick for me, then quick sorts instead of filters.
  // Last played sits right under Pick for me: the cards most recently played by the
  // chosen child, else on the chosen player, else in the household.
  // Last played is the default; Newest flips to Oldest, A to Z to Z to A (both marked with a
  // flip sign), and Shuffle becomes Shuffle again once it is on. While a card plays, the cards
  // can be put away again; the arrows turn the cards a screen at a time, unless the
  // address put big arrows beside the cards instead.
  import { nextSort, SORT_BUTTONS, type JukeboxSort } from "../jukebox-browse";
  import { m } from "../paraglide/messages.js";
  import Icon from "./Icon.svelte";
  import JukeboxArrows from "./JukeboxArrows.svelte";

  let {
    sort,
    picks,
    ends,
    arrows = true,
    onsort,
    onpicks,
    onhide,
    onturn,
  }: {
    sort: JukeboxSort;
    picks: boolean;
    ends: { start: boolean; end: boolean };
    arrows?: boolean;
    onsort: (sort: JukeboxSort) => void;
    onpicks: () => void;
    onhide?: (() => void) | undefined;
    onturn: (direction: 1 | -1) => void;
  } = $props();
  const labels: Record<JukeboxSort, () => string> = {
    popular: m.jukebox_sort_popular,
    newest: m.jukebox_sort_newest,
    oldest: m.jukebox_sort_oldest,
    az: m.jukebox_sort_az,
    za: m.jukebox_sort_za,
    shuffle: m.jukebox_sort_shuffle,
    recent: m.jukebox_sort_recent,
  };

  function label(button: readonly JukeboxSort[]): string {
    if (button.includes("shuffle"))
      return sort === "shuffle" ? m.library_shuffle_again() : m.jukebox_sort_shuffle();
    return labels[button.includes(sort) ? sort : (button[0] ?? "popular")]();
  }
</script>

<div class="browse">
  <div class="lead">
    {#if picks}<button type="button" class="picks" aria-label={m.picks_title()} onclick={onpicks}>
        <Icon name="sparkle" size="1.3rem" /><span class="word">{m.picks_title()}</span>
      </button>{/if}
    <button
      type="button"
      class="recent"
      class:on={sort === "recent"}
      aria-pressed={sort === "recent"}
      aria-label={m.jukebox_sort_recent()}
      onclick={() => onsort("recent")}
    >
      <Icon name="history" size="1.2rem" /><span class="word">{m.jukebox_sort_recent()}</span>
    </button>
  </div>
  <div class="sorts" role="group" aria-label={m.jukebox_sort()}>
    {#each SORT_BUTTONS as button (button[0])}
      {@const on = (button as readonly JukeboxSort[]).includes(sort)}
      {@const shuffle = button[0] === "shuffle"}
      <button
        type="button"
        class:on
        aria-pressed={on}
        aria-label={shuffle ? label(button) : undefined}
        onclick={() => onsort(nextSort(button, sort))}
      >
        {#if shuffle}<Icon name="shuffle" size="1.2rem" /><span class="shuffle-word">
            {label(button)}
          </span>{:else}{label(button)}{/if}{#if button.length > 1}<span
            class="flip"
            aria-hidden="true"
          >
            <Icon name="swap" size="1rem" />
          </span>{/if}
      </button>
    {/each}
  </div>
  <div class="tools">
    {#if onhide}<button type="button" class="hide" onclick={onhide}>
        <Icon name="up" size="1.2rem" /><span class="word">{m.jukebox_page_hide_cards()}</span>
      </button>{/if}
    {#if arrows}<JukeboxArrows look="bar" start={ends.start} end={ends.end} {onturn} />{/if}
  </div>
</div>

<style>
  .browse {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.5rem;
  }
  /* Pick for me with Last played right under it, the same width. */
  .lead {
    display: grid;
    gap: 0.4rem;
    flex: none;
  }
  .lead button {
    justify-content: center;
  }
  .sorts {
    display: flex;
    flex-wrap: wrap;
    gap: 0.4rem;
    flex: 1;
    min-width: 0;
  }
  button {
    display: inline-flex;
    align-items: center;
    gap: 0.4rem;
    min-height: var(--hit-target);
    padding: 0.35rem 0.95rem;
    border: 1px solid var(--border-subtle);
    border-radius: 999px;
    background: var(--bg-surface);
    color: var(--text-primary);
    font-size: 0.95rem;
    font-weight: 600;
    cursor: pointer;
    touch-action: manipulation;
  }
  .on {
    border-color: var(--accent-kit);
    background: color-mix(in srgb, var(--accent-kit) 14%, var(--bg-surface));
    box-shadow: inset 0 0 0 1px var(--accent-kit);
  }
  .flip {
    display: inline-flex;
    color: var(--text-secondary);
  }
  .tools {
    display: flex;
    gap: 0.4rem;
    margin-inline-start: auto;
  }
  .picks {
    border: 0;
    background: var(--accent-kit);
    color: var(--text-on-accent);
  }
  button:focus-visible {
    outline: 3px solid var(--accent-bard);
    outline-offset: 2px;
  }
  /* On a phone Pick for me and Last played show their pictures and the sorts get shorter; the
     sorts take a second row when they do not fit beside them. */
  @media (max-width: 40rem) {
    .browse,
    .tools {
      flex-wrap: nowrap;
      gap: 0.25rem;
    }
    .sorts {
      gap: 0.25rem;
    }
    .browse {
      flex-wrap: wrap;
    }
    button {
      padding: 0.3rem 0.45rem;
      font-size: 0.8rem;
      white-space: nowrap;
    }
    .tools button,
    .picks {
      flex: none;
    }
    .picks {
      flex: none;
      width: var(--hit-target);
      padding: 0;
      justify-content: center;
    }
    .lead {
      display: contents;
    }
    .picks .word,
    .hide .word,
    .recent .word {
      display: none;
    }
    .recent {
      flex: none;
      width: var(--hit-target);
      padding: 0;
      justify-content: center;
    }
    .flip,
    .shuffle-word {
      display: none;
    }
    .tools {
      margin-inline-start: 0;
    }
    .hide {
      width: var(--hit-target);
      padding: 0;
      justify-content: center;
    }
  }
</style>
