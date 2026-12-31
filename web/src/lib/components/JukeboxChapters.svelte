<script lang="ts">
  // The playing card's chapters in the remote: each with its icon, number and name.
  // The list rests with the playing chapter one row down from the top. A child can scroll it
  // by dragging or with its arrows, and tap a chapter to play it; it goes back to the playing
  // chapter only after 30 seconds with nobody touching it. A card's chapters are read once and
  // kept in memory, and the list stays as it is while the player reports. Its arrows land on
  // a chapter's edge and grey out at the ends, like the cards'.
  import type { HeraldCardDetail } from "../api/types.gen";
  import type { JukeboxClient } from "../jukebox-client";
  import { dragScroll } from "../drag-scroll";
  import { CHAPTER_REFOCUS_MS, chapterScroll } from "../jukebox-remote";
  import { glideTo, measureRows, scrollEnds, turnTarget, viewOf } from "../jukebox-scroll";
  import { m } from "../paraglide/messages.js";
  import Icon from "./Icon.svelte";
  import JukeboxArrows from "./JukeboxArrows.svelte";

  let {
    card,
    playing,
    client,
    enabled,
    onplay,
  }: {
    card: string;
    playing: string;
    client: JukeboxClient;
    enabled: boolean;
    onplay: (chapter: string) => void;
  } = $props();
  // Derived, so a player report with the same card and chapter changes nothing below.
  let cardId = $derived(card);
  let playingKey = $derived(playing);
  let detail = $state.raw<HeraldCardDetail | null>(null);
  let list = $state<HTMLOListElement | null>(null);
  let listHeight = $state(0);
  let ends = $state({ start: true, end: true });
  let touched = 0;
  let refocus: ReturnType<typeof setTimeout> | undefined;

  $effect(() => {
    const id = cardId;
    detail = client.cachedCard(id);
    if (!detail)
      client.card(id).then(
        (found) => {
          if (cardId === id) detail = found;
        },
        () => undefined,
      );
  });
  let current = $derived(
    detail ? detail.chapters.findIndex((chapter) => chapter.key === playingKey) : -1,
  );

  function rest() {
    const box = list;
    if (!box) return;
    const rows = [...box.children].map((row) => (row as HTMLElement).offsetTop - box.offsetTop);
    // The chapter before shows above only when both fit, give or take: long names make taller rows.
    const pair = (rows[current + 1] ?? box.scrollHeight) - (rows[current - 1] ?? 0);
    const lead = box.clientHeight >= 0.9 * pair ? 1 : 0;
    box.scrollTop = chapterScroll(rows, current, box.scrollHeight - box.clientHeight, lead);
  }
  // A new chapter, the list arriving or changing size moves it, only when nobody touched it
  // for 30 seconds.
  $effect(() => {
    void current;
    void list;
    void listHeight;
    if (Date.now() - touched >= CHAPTER_REFOCUS_MS) queueMicrotask(rest);
  });
  function touch() {
    touched = Date.now();
    clearTimeout(refocus);
    refocus = setTimeout(rest, CHAPTER_REFOCUS_MS);
  }
  $effect(() => () => clearTimeout(refocus));
  // Any touch, wheel or key in the list counts as a child using it.
  function handled(node: HTMLElement) {
    const kinds = ["pointerdown", "wheel", "touchstart", "keydown"] as const;
    for (const kind of kinds) node.addEventListener(kind, touch, { passive: true });
    return {
      destroy() {
        for (const kind of kinds) node.removeEventListener(kind, touch);
      },
    };
  }
  function turn(direction: 1 | -1) {
    touch();
    if (list)
      glideTo(list, turnTarget(measureRows(list, list.children), viewOf(list), direction, 0));
  }
  function measure() {
    if (list) ends = scrollEnds(viewOf(list), true);
  }
  $effect(() => {
    void detail;
    void listHeight;
    queueMicrotask(measure);
  });
</script>

{#if detail && detail.chapters.length > 0}
  <div class="wrap" use:handled>
    <ol
      class="chapters"
      aria-label={m.jukebox_page_chapters_of({ title: detail.title })}
      bind:this={list}
      bind:clientHeight={listHeight}
      use:dragScroll
      onscroll={measure}
    >
      {#each detail.chapters as chapter, index (chapter.key)}
        <li class:current={index === current}>
          <button
            type="button"
            disabled={!enabled}
            aria-current={index === current ? "true" : undefined}
            aria-label={m.jukebox_page_play_chapter({
              chapter: chapter.title || String(index + 1),
            })}
            onclick={() => onplay(chapter.key)}
          >
            {#if chapter.icon}<img class="icon" src={chapter.icon} alt="" />{:else}<span
                class="icon none"
              >
                <Icon name="music" size="1.1rem" />
              </span>{/if}
            <span class="number">{chapter.label || index + 1}</span>
            <span class="name">{chapter.title}</span>
          </button>
        </li>
      {/each}
    </ol>
    <JukeboxArrows look="side" start={ends.start} end={ends.end} onturn={turn} />
  </div>
{/if}

<style>
  .wrap {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto;
    gap: 0.4rem;
    height: 100%;
    min-height: 0;
  }
  .chapters {
    display: grid;
    align-content: start;
    gap: 0.25rem;
    min-height: 0;
    margin: 0;
    padding: 0;
    list-style: none;
    overflow-y: auto;
    -webkit-overflow-scrolling: touch;
    overscroll-behavior: contain;
  }
  li {
    min-width: 0;
  }
  li button {
    display: grid;
    grid-template-columns: auto auto minmax(0, 1fr);
    align-items: center;
    gap: 0.5rem;
    width: 100%;
    min-height: 2.75rem;
    padding: 0.25rem 0.5rem;
    border: 0;
    border-radius: var(--radius-md);
    background: var(--bg-surface-raised);
    color: var(--text-primary);
    text-align: start;
    cursor: pointer;
    touch-action: manipulation;
  }
  .current button {
    background: color-mix(in srgb, var(--accent-kit) 22%, var(--bg-surface-raised));
    box-shadow: inset 0 0 0 2px var(--accent-kit);
  }
  li button:disabled {
    cursor: default;
  }
  li:not(.current) button:disabled {
    opacity: 0.75;
  }
  li button:focus-visible {
    outline: 3px solid var(--accent-bard);
    outline-offset: -3px;
  }
  .icon {
    width: 2rem;
    height: 2rem;
    image-rendering: pixelated;
    filter: brightness(var(--art-brightness, 1));
  }
  .icon.none {
    display: grid;
    place-items: center;
    color: var(--text-secondary);
  }
  .number {
    display: grid;
    place-items: center;
    min-width: 1.6rem;
    height: 1.6rem;
    padding: 0 0.35rem;
    border-radius: 999px;
    background: var(--accent-kit);
    color: var(--text-on-accent);
    font-weight: 700;
    font-size: 0.8rem;
  }
  .name {
    font-size: 0.9rem;
    font-weight: 600;
    line-height: 1.2;
    display: -webkit-box;
    -webkit-line-clamp: 3;
    line-clamp: 3;
    -webkit-box-orient: vertical;
    overflow: hidden;
    overflow-wrap: anywhere;
  }
</style>
