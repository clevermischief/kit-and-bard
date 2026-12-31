<script lang="ts">
  import type { CardStreamHealth, ContentTitle, LibraryCard } from "../api/types.gen";
  import type { NearView } from "../near-view";
  import { m } from "../paraglide/messages.js";
  import { getLocale } from "../paraglide/runtime.js";
  import Icon from "./Icon.svelte";
  type DateField = "added_at" | "changed_at" | "played_at";
  let {
    card,
    stream,
    matchedTitles = [],
    favourite = false,
    stars = 0,
    hasNotes = false,
    visibility = "library",
    selectionMode = false,
    selected = false,
    selectionDisabled = false,
    shownDate = null,
    ahead,
    onpick = () => {},
    onactivate,
    onopen,
  }: {
    card: LibraryCard;
    ahead?: NearView | undefined;
    shownDate?: DateField | null;
    stream?: CardStreamHealth | undefined;
    matchedTitles?: ContentTitle[];
    favourite?: boolean;
    stars?: number;
    hasNotes?: boolean;
    visibility?: string;
    selectionMode?: boolean;
    selected?: boolean;
    selectionDisabled?: boolean;
    onpick?: () => void;
    onactivate?: (event: MouseEvent) => void;
    onopen: () => void;
  } = $props();
  let failedCover = $state(""),
    failedDigital = $state(""),
    near = $state(false),
    loaded = $state("");
  const cover = $derived(
    card.cover_url !== failedCover
      ? card.cover_url
      : card.photo_url === card.cover_url && card.digital_cover_url !== failedDigital
        ? card.digital_cover_url
        : "",
  );
  function imageFailed(url: string) {
    if (url === card.cover_url) failedCover = url;
    else failedDigital = url;
  }
  // The cover starts loading a couple of screens ahead and fades in once drawn.
  function watchCover(node: Element) {
    if (near) return;
    if (!ahead) {
      near = true;
      return;
    }
    return ahead.watch(node, () => {
      near = true;
    });
  }
  const dates = new Intl.DateTimeFormat(getLocale(), { dateStyle: "medium" });
  const exactDates = new Intl.DateTimeFormat(getLocale(), {
    dateStyle: "full",
    timeStyle: "short",
  });
  let kind = $derived(
    card.kind === "official"
      ? m.library_official()
      : card.kind === "myo"
        ? m.library_myo()
        : m.library_other(),
  );
  // A tile shows one date, the one the library is sorted by; all of them are in card details.
  const labels: Record<DateField, () => string> = {
    added_at: m.library_added,
    changed_at: m.library_changed,
    played_at: m.library_played,
  };
  const sortedDate = $derived.by(() => {
    if (!shownDate) return null;
    const value = card[shownDate];
    return value === null ? null : { label: labels[shownDate](), value };
  });
</script>

<article
  class="library-card"
  class:selected
  class:selecting={selectionMode}
  aria-label={card.title}
  data-card-id={card.id}
>
  <label class="selection-toggle">
    <input
      type="checkbox"
      aria-label={m.library_select_card({ title: card.title })}
      checked={selected}
      disabled={selectionDisabled}
      onchange={onpick}
    />
  </label>
  <button
    class="cover-button"
    class:pending={!!cover && loaded !== cover}
    {@attach watchCover}
    aria-label={selectionMode
      ? m.library_select_card({ title: card.title })
      : m.card_open({ title: card.title })}
    aria-pressed={selectionMode ? selected : undefined}
    disabled={selectionDisabled}
    onclick={onactivate ?? onopen}
  >
    {#if cover}
      {#if near}<img
          class="cover"
          src={cover}
          alt=""
          decoding="async"
          draggable="false"
          onload={(e) => (loaded = e.currentTarget.getAttribute("src") ?? "")}
          onerror={(e) => imageFailed(e.currentTarget.getAttribute("src") ?? "")}
        />{/if}
    {:else}<div class="missing-cover" aria-hidden="true">
        <Icon name="music" size="2.5rem" />
      </div>{/if}
  </button>
  <div class="card-copy">
    <p class="kind">{kind}</p>
    {#if favourite || stars > 0 || hasNotes || visibility !== "library" || stream}<p
        class="local-badges"
      >
        {#if stream}<span class="stream" class:down={stream.problems > 0}>
            <Icon
              name={stream.problems > 0 ? "alert" : "stream"}
              size="0.85rem"
            />{stream.problems > 0 ? m.library_stream_down() : m.library_stream_badge()}
          </span>{/if}{#if visibility !== "library"}<span>
            {m.library_archived()}
          </span>{/if}{#if favourite}<span>
            {m.library_favourite_badge()}
          </span>{/if}{#if stars > 0}<span>
            {m.library_stars_badge({ count: String(stars) })}
          </span>{/if}{#if hasNotes}<span>{m.card_has_notes()}</span>{/if}
      </p>{/if}
    <h3 title={card.title}>{card.title}</h3>
    {#if matchedTitles.length}<ul class="matched-titles">
        {#each matchedTitles as match (`${match.chapter}:${match.track}`)}<li>
            <button onclick={onopen}>
              {match.track === 0
                ? m.library_match_chapter({ number: String(match.chapter), title: match.title })
                : m.library_match_track({
                    chapter: String(match.chapter),
                    track: String(match.track),
                    title: match.title,
                  })}
            </button>
          </li>{/each}
      </ul>{/if}
    {#if card.author}<p class="author">{card.author}</p>{/if}
    {#if card.series}<p class="series">{card.series}</p>{/if}
    {#if card.duration !== null}<p class="duration">
        {m.library_minutes({ minutes: String(Math.round(card.duration / 60)) })}
      </p>{/if}
    {#if sortedDate}<p class="when">
        <time
          datetime={new Date(sortedDate.value).toISOString()}
          title={exactDates.format(sortedDate.value)}
        >
          {sortedDate.label}
          {dates.format(sortedDate.value)}
        </time>
      </p>{/if}
  </div>
</article>

<style>
  /* Every tile is the same shape: a fixed cover box, then the
     details. A title shows up to four lines, the author and series all of theirs: a long
     one makes its row of tiles taller together. */
  .library-card {
    display: flex;
    flex-direction: column;
    height: 100%;
    position: relative;
    min-width: 0;
    overflow: hidden;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
    background: var(--bg-surface);
    box-shadow: var(--shadow-raised);
  }
  .selected {
    outline: 3px solid var(--text-primary);
    outline-offset: -3px;
  }
  .selection-toggle {
    position: absolute;
    inset-block-start: 0.4rem;
    inset-inline-start: 0.4rem;
    z-index: 1;
    display: inline-grid;
    place-items: center;
    min-width: var(--hit-target);
    min-height: var(--hit-target);
    padding: 0.4rem;
    border-radius: var(--radius-sm);
    background: var(--bg-surface);
    opacity: 0;
    pointer-events: none;
  }
  .selecting .selection-toggle,
  .library-card:hover .selection-toggle,
  .library-card:focus-within .selection-toggle {
    opacity: 1;
    pointer-events: auto;
  }
  .cover-button {
    -webkit-touch-callout: none;
    user-select: none;
  }
  @media (hover: none) {
    .library-card:not(.selecting) .selection-toggle {
      display: none;
    }
  }
  .cover {
    display: block;
    width: 100%;
    height: 100%;
    object-fit: contain;
    transition: opacity 0.2s ease-out;
  }
  /* The cover box is always the usual card shape; a cover of another shape fits inside it whole. */
  .cover-button {
    aspect-ratio: 250 / 396;
    background: var(--bg-surface-raised);
    overflow: hidden;
  }
  .pending .cover {
    opacity: 0;
  }
  .cover-button {
    display: block;
    width: 100%;
    padding: 0;
  }
  .cover-button:focus-visible {
    outline-offset: -4px;
  }
  .missing-cover {
    height: 100%;
    display: grid;
    place-items: center;
    background: linear-gradient(
      140deg,
      color-mix(in srgb, var(--accent-kit) 30%, var(--bg-surface-raised)),
      color-mix(in srgb, var(--accent-bard) 30%, var(--bg-surface-raised))
    );
    color: var(--text-primary);
  }
  .card-copy {
    flex: 1;
    padding: 0.7rem 0.8rem 0.8rem;
  }
  .local-badges {
    display: flex;
    flex-wrap: nowrap;
    overflow: hidden;
    gap: 0.4rem;
    font-size: var(--font-size-min);
    color: var(--text-secondary);
    margin-bottom: 0.4rem;
  }
  .local-badges span {
    flex: none;
    white-space: nowrap;
    padding: 0.1rem 0.35rem;
    background: var(--bg-surface-raised);
    border-radius: var(--radius-sm);
  }
  .local-badges .stream {
    display: inline-flex;
    align-items: center;
    gap: 0.25rem;
  }
  .local-badges .down {
    color: var(--status-error);
    font-weight: 600;
  }
  .kind {
    font-size: var(--font-size-min);
    color: var(--text-secondary);
    margin-bottom: 0.25rem;
  }
  h3 {
    font-weight: 650;
    font-size: 1rem;
    line-height: 1.3;
    min-height: 2.6em;
    overflow-wrap: anywhere;
    display: -webkit-box;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 4;
    line-clamp: 4;
    overflow: hidden;
  }
  .author,
  .series {
    overflow-wrap: anywhere;
  }
  .kind,
  .duration,
  .when {
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .matched-titles {
    margin-top: 0.5rem;
    display: grid;
    gap: 0.4rem;
  }
  .matched-titles button {
    font-size: 0.8rem;
    text-align: start;
    text-decoration: underline;
    text-underline-offset: 0.15em;
    overflow-wrap: anywhere;
    padding-block: 0.3rem;
  }
  .matched-titles button:focus-visible {
    outline: 2px solid var(--text-primary);
  }
  .author,
  .series,
  .duration {
    color: var(--text-secondary);
    font-size: 0.8rem;
    margin-top: 0.2rem;
  }
  .when {
    color: var(--text-secondary);
    font-size: 0.75rem;
    margin-top: 0.4rem;
  }
  /* Phones: cover, title and length only; the rest is one tap away in card details. */
  @media (max-width: 639px) {
    .card-copy {
      padding: 0.6rem 0.7rem 0.75rem;
    }
    .kind,
    .author,
    .series {
      display: none;
    }
    h3 {
      font-size: 0.85rem;
    }
    .duration {
      font-size: 0.8rem;
    }
  }
</style>
