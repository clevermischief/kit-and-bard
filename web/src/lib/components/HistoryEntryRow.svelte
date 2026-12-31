<script lang="ts">
  // One listened item in Activity: the time, what played with its icon before the
  // chapter title, the player and how long, and the card's cover on the right.
  import type { Entry } from "../api/types.gen";
  import { playbackSourceLabel } from "../activity";
  import { playedTitle } from "../history";
  import { chapterText } from "../player-presentation";
  import { m } from "../paraglide/messages.js";
  import PixelIcon from "./PixelIcon.svelte";

  let {
    entry,
    shell,
    time,
    exact,
    listened,
    oninspect,
  }: {
    entry: Entry;
    shell: string;
    time: string;
    exact: string;
    listened: string;
    oninspect: (entry: Entry, event: MouseEvent) => void;
  } = $props();
  let failedCover = $state("");
  let played = $derived(
    playedTitle(entry.chapter_title, entry.track_title) ||
      chapterText(entry.chapter_label) ||
      (entry.chapter_key
        ? m.history_chapter({ key: entry.chapter_key })
        : m.history_unknown_chapter()),
  );
</script>

<li
  class="entry"
  class:with-cover={entry.cover_url && failedCover !== entry.cover_url}
  style={`--entry-shell:${shell}`}
>
  <time class="when" datetime={new Date(entry.started_at).toISOString()} title={exact}>{time}</time>
  <div class="what">
    {#if entry.inspectable}<button class="card-link" onclick={(event) => oninspect(entry, event)}>
        {entry.card_title || entry.card_id}
      </button>{:else}<strong>{entry.card_title || entry.card_id}</strong>{/if}
    <p class="played">
      {#if entry.icon_url}<PixelIcon src={entry.icon_url} size={22} />{/if}<span>{played}</span>
    </p>
    <p class="meta">
      <span class="dot" aria-hidden="true"></span>{entry.player_name}<span>
        · {playbackSourceLabel(entry.source)}
      </span>{#if listened}<span>· {listened}</span>{/if}
    </p>
  </div>
  {#if entry.cover_url && failedCover !== entry.cover_url}
    <img
      class="cover"
      src={entry.cover_url}
      alt=""
      loading="lazy"
      decoding="async"
      onerror={() => (failedCover = entry.cover_url)}
    />
  {/if}
</li>

<style>
  .entry {
    display: grid;
    grid-template-columns: 4.5rem minmax(0, 1fr);
    gap: 0.75rem;
    align-items: start;
    padding: 0.8rem 1rem;
    border-top: 1px solid var(--border-subtle);
  }
  .entry:first-child {
    border-top: 0;
  }
  .with-cover {
    grid-template-columns: 4.5rem minmax(0, 1fr) auto;
  }
  .when {
    color: var(--text-secondary);
    font-size: 0.85rem;
    font-variant-numeric: tabular-nums;
    padding-top: 0.1rem;
  }
  .what {
    min-width: 0;
    overflow-wrap: anywhere;
  }
  .played {
    display: flex;
    align-items: flex-start;
    gap: 0.4rem;
    margin-top: 0.15rem;
    color: var(--text-secondary);
    font-size: 0.875rem;
  }
  .played :global(.pixel-icon) {
    margin-top: 0.05rem;
    border-radius: 3px;
    background: var(--icon-screen);
  }
  .meta {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.3rem;
    margin-top: 0.2rem;
    color: var(--text-secondary);
    font-size: var(--font-size-min);
  }
  .dot {
    width: 0.6rem;
    height: 0.6rem;
    border-radius: 50%;
    background: var(--entry-shell);
    border: 1px solid var(--shell-outline);
  }
  .card-link {
    display: inline-flex;
    align-items: center;
    padding: 0;
    min-height: var(--hit-target);
    color: var(--accent-kit);
    font-weight: 650;
    text-align: start;
    text-decoration: underline;
    text-underline-offset: 0.15em;
  }
  .cover {
    width: 2.75rem;
    height: 4.25rem;
    object-fit: cover;
    border: 1px solid var(--border-subtle);
    border-radius: 0.4rem;
    background: var(--bg-surface-raised);
  }
  @media (max-width: 639px) {
    .entry {
      grid-template-columns: 3.75rem minmax(0, 1fr);
      padding: 0.75rem;
      gap: 0.6rem;
    }
    .with-cover {
      grid-template-columns: 3.75rem minmax(0, 1fr) auto;
    }
  }
  /* A narrow row (a small phone, or larger text): the time goes above what played. In rem,
     so it follows the text size. */
  @container history-day (max-width: 24rem) {
    .entry,
    .with-cover {
      grid-template-columns: minmax(0, 1fr);
      grid-template-areas: "when" "what";
      row-gap: 0.15rem;
    }
    .with-cover {
      grid-template-columns: minmax(0, 1fr) auto;
      grid-template-areas: "when cover" "what cover";
    }
    .when {
      grid-area: when;
      padding-top: 0;
    }
    .what {
      grid-area: what;
    }
    .cover {
      grid-area: cover;
      align-self: center;
    }
  }
</style>
