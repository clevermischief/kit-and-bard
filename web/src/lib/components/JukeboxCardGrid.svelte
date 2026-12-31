<script lang="ts">
  // The jukebox's cards as big covers: one tap plays the card on the chosen player and then
  // offers its chapters. This is the only part of the page that scrolls. As in the
  // Library, tiles are added 48 at a time while the end of the list is within three
  // screens of this area's own scrolling, and each cover loads only when it comes near; the
  // covers just below the view start loading once the cards stop moving. The arrows
  // turn a screen at a time onto a row's edge, and grey out at the ends (jukebox-scroll.ts).
  // rail "side" puts the big arrows beside the cards; "bottom" puts them under the cards, up on
  // the left half and down on the right, where a thumb reaches from the screen's edge.
  import { tick } from "svelte";
  import type { HeraldCard } from "../api/types.gen";
  import { dragScroll } from "../drag-scroll";
  import {
    glideTo,
    measureRows,
    scrollEnds,
    turnTarget,
    viewOf,
    warmCovers,
  } from "../jukebox-scroll";
  import { browserEnvironment, nearView } from "../near-view";
  import { m } from "../paraglide/messages.js";
  import Icon from "./Icon.svelte";
  import JukeboxArrows from "./JukeboxArrows.svelte";

  const BATCH = 48;
  let {
    cards,
    playing,
    enabled,
    busy,
    resetKey,
    away = false,
    compact = false,
    rail = "",
    columns = 0,
    ends = $bindable({ start: true, end: true }),
    onplay,
  }: {
    cards: HeraldCard[];
    playing: string;
    enabled: boolean;
    busy: string;
    resetKey: string;
    away?: boolean;
    compact?: boolean;
    rail?: "" | "side" | "bottom";
    columns?: number;
    ends?: { start: boolean; end: boolean };
    onplay: (card: HeraldCard) => void;
  } = $props();
  let broken = $state(new Set<string>());
  let page = $state(1);
  let visible = $derived(cards.slice(0, page * BATCH));
  let area = $state<HTMLElement | null>(null);
  let list = $state<HTMLElement | null>(null);
  let sentinel = $state<HTMLElement | null>(null);
  const tilesAhead = nearView(3, { ...browserEnvironment(), scroller: () => area });

  /** Turns the cards a screen up (-1) or down (1), for children who find dragging hard. */
  export async function turn(direction: 1 | -1) {
    if (!area || !list) return;
    // Going down, the next screens are added first, so the turn lands on real rows and the
    // end is the real end.
    while (
      direction > 0 &&
      page * BATCH < cards.length &&
      area.scrollTop + area.clientHeight * 3 > area.scrollHeight
    ) {
      page++;
      await tick();
    }
    const target = turnTarget(measureRows(area, list.children), viewOf(area), direction);
    warmCovers(area, target);
    glideTo(area, target);
  }

  function measure() {
    if (area) ends = scrollEnds(viewOf(area), visible.length >= cards.length);
  }
  let settle: ReturnType<typeof setTimeout> | undefined;
  function scrolled() {
    measure();
    clearTimeout(settle);
    settle = setTimeout(() => {
      if (area) warmCovers(area);
    }, 150);
  }
  $effect(() => () => clearTimeout(settle));
  $effect(() => {
    void resetKey;
    page = 1;
    if (area) area.scrollTop = 0;
  });
  // The ends move when tiles are added, the list changes or the area changes size.
  $effect(() => {
    void visible.length;
    void away;
    if (!area) return;
    const box = area;
    queueMicrotask(measure);
    const sized = new ResizeObserver(() => {
      measure();
      warmCovers(box);
    });
    sized.observe(box);
    return () => sized.disconnect();
  });
  $effect(() => {
    void visible.length; // watching again after each batch adds another while still in range
    if (!sentinel) return;
    return tilesAhead.watch(sentinel, () => {
      if (page * BATCH < cards.length) page++;
    });
  });
</script>

<div class="cards" class:away class:railed={rail === "side"} class:floored={rail === "bottom"}>
  <section
    class="scroller"
    class:compact
    class:sized={columns > 0}
    aria-label={m.jukebox_page_cards()}
    bind:this={area}
    use:dragScroll
    onscroll={scrolled}
  >
    {#if cards.length === 0}<p class="empty">{m.jukebox_page_no_cards()}</p>{/if}
    <ul
      bind:this={list}
      style={columns > 0 ? `--columns:${columns}` : undefined}
      class:fixed={columns > 0}
    >
      {#each visible as card (card.id)}
        <li class:current={card.id === playing}>
          <button
            type="button"
            class="play"
            aria-label={m.jukebox_page_play_card({ title: card.title })}
            disabled={!enabled || busy !== ""}
            class:sending={busy === `card-${card.id}`}
            onclick={() => onplay(card)}
          >
            {#if card.cover && !broken.has(card.id)}
              <img
                src={card.cover}
                alt=""
                loading="lazy"
                decoding="async"
                onerror={() => (broken = new Set([...broken, card.id]))}
              />
            {:else}<span class="blank"><Icon name="music" size="2.5rem" /></span>{/if}
            <span class="title">{card.title}</span>
          </button>
        </li>
      {/each}
    </ul>
    {#if visible.length < cards.length}<div
        class="more"
        bind:this={sentinel}
        aria-hidden="true"
      ></div>{/if}
  </section>
  {#if rail && cards.length > 0}<JukeboxArrows
      look={rail === "bottom" ? "bottom" : "rail"}
      start={ends.start}
      end={ends.end}
      onturn={(direction) => void turn(direction)}
    />{/if}
</div>

<style>
  .cards {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    grid-template-rows: minmax(0, 1fr);
    min-height: 0;
  }
  .railed {
    grid-template-columns: minmax(0, 1fr) auto;
    gap: 0.6rem;
  }
  .floored {
    grid-template-rows: minmax(0, 1fr) auto;
    gap: 0.6rem;
  }
  .scroller {
    min-height: 0;
    overflow-y: auto;
    -webkit-overflow-scrolling: touch;
    overscroll-behavior: contain;
    padding: 0.35rem 0.35rem 0.75rem;
    margin: 0 -0.35rem;
  }
  ul {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(min(8rem, 40vw), 1fr));
    gap: 0.9rem;
    list-style: none;
    margin: 0;
    padding: 0;
  }
  ul.fixed {
    grid-template-columns: repeat(var(--columns), minmax(0, 1fr));
  }
  /* In columns the covers are sized so two whole rows always show (one on a short screen,
     where two would make them too small), and a turn moves that many rows. */
  .sized {
    container-type: size;
    --rows: 2;
  }
  @media (max-height: 45rem) {
    .sized {
      --rows: 1;
    }
  }
  .sized ul.fixed {
    --tile: min(
      calc((100cqw - 3 * 0.9rem) / var(--columns)),
      calc(((100cqh - 1.1rem) / var(--rows) - 5rem) * 250 / 396)
    );
    grid-template-columns: repeat(var(--columns), var(--tile));
    justify-content: center;
  }
  /* Leave room for a full cover and three title lines above the fold on short displays. */
  .scroller.compact {
    container-type: size;
  }
  .compact ul:not(.fixed) {
    grid-template-columns: repeat(auto-fill, minmax(min(6rem, 100%), 1fr));
  }
  @supports (height: 1cqh) {
    .compact ul:not(.fixed) {
      --tile: min(100cqw, 9rem, max(var(--hit-target), calc((100cqh - 4.7rem) * 250 / 396)));
      grid-template-columns: repeat(auto-fill, var(--tile));
      justify-content: space-evenly;
    }
  }
  li {
    position: relative;
    min-width: 0;
  }
  .play {
    display: grid;
    gap: 0.4rem;
    width: 100%;
    padding: 0;
    border: 0;
    background: none;
    color: var(--text-primary);
    text-align: start;
    cursor: pointer;
    touch-action: manipulation;
  }
  img,
  .blank {
    width: 100%;
    aspect-ratio: 250 / 396;
    object-fit: cover;
    border-radius: var(--radius-lg);
    background: var(--bg-surface-raised);
    box-shadow: 0 2px 8px var(--shell-shadow);
    transition: transform 0.12s;
    filter: brightness(var(--art-brightness, 1));
  }
  .blank {
    display: grid;
    place-items: center;
    color: var(--text-secondary);
  }
  .current img,
  .current .blank {
    outline: 4px solid var(--accent-kit);
    outline-offset: 3px;
  }
  .title {
    font-size: 0.95rem;
    font-weight: 600;
    line-height: 1.25;
    display: -webkit-box;
    -webkit-line-clamp: 3;
    line-clamp: 3;
    -webkit-box-orient: vertical;
    overflow: hidden;
    overflow-wrap: anywhere;
  }
  .play:active:not(:disabled) img,
  .play:active:not(:disabled) .blank {
    transform: scale(0.95);
  }
  .play:disabled {
    cursor: default;
  }
  .play:disabled img,
  .play:disabled .blank {
    opacity: 0.55;
  }
  .sending img {
    opacity: 0.7;
  }
  .play:focus-visible {
    outline: none;
  }
  .play:focus-visible img,
  .play:focus-visible .blank {
    outline: 4px solid var(--accent-bard);
    outline-offset: 3px;
  }
  .empty {
    color: var(--text-secondary);
    text-align: center;
  }
  .more {
    height: 1px;
  }
  /* Put away while a card plays, but kept with its pictures loaded for when it opens again. */
  .away {
    display: none;
  }
  @media (min-width: 64rem) {
    ul:not(.fixed) {
      grid-template-columns: repeat(auto-fill, minmax(10rem, 1fr));
      gap: 1.1rem;
    }
  }
  @media (prefers-reduced-motion: reduce) {
    img,
    .blank {
      transition: none;
    }
  }
</style>
