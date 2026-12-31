<script lang="ts">
  // Every icon Studio knows, to browse: by source (your uploads, your MYO cards,
  // every card in your library, Yoto's icons), still or moving, searched, and ordered by
  // use in your library, name or date, either way. Used by the chapter and track icon
  // picker, Your icons and Pixel Lab's copy of an icon.
  import type { Snippet } from "svelte";
  import { m } from "../paraglide/messages.js";
  import type { BuilderIconChoice } from "../api/types.gen";
  import {
    browseIcons,
    ICON_FILTER_SOURCES,
    ICON_KINDS,
    ICON_SORTS,
    type IconFilterSource,
    type IconKind,
    type IconSort,
  } from "../icon-picker";
  import IconGrid from "./IconGrid.svelte";

  let {
    icons,
    selected = "",
    source = $bindable("all"),
    extra,
    onpick,
  }: {
    icons: readonly BuilderIconChoice[];
    selected?: string;
    source?: IconFilterSource;
    extra?: Snippet;
    onpick: (icon: BuilderIconChoice) => void;
  } = $props();
  let kind = $state<IconKind>("all"),
    sort = $state<IconSort>("used"),
    query = $state("");
  const id = $props.id();
  const shown = $derived(browseIcons(icons, { source, kind, sort, query }));
  const count = (s: IconFilterSource) =>
    s === "all" ? icons.length : icons.filter((i) => i.sources.includes(s)).length;
  const sourceNames: Record<IconFilterSource, () => string> = {
    all: m.icon_browser_all,
    uploads: m.icon_picker_tab_uploads,
    cards: m.icon_browser_myo,
    library: m.icon_browser_library,
    yoto: m.icon_picker_tab_yoto,
  };
  const kindNames: Record<IconKind, () => string> = {
    all: m.icon_browser_kind_all,
    still: m.icon_browser_kind_still,
    moving: m.icon_browser_kind_moving,
  };
  const sortNames: Record<IconSort, () => string> = {
    used: m.icon_browser_sort_used,
    least: m.icon_browser_sort_least,
    az: m.icon_browser_sort_az,
    za: m.icon_browser_sort_za,
    newest: m.icon_browser_sort_newest,
    oldest: m.icon_browser_sort_oldest,
  };
</script>

<div class="browser">
  <div class="chips" role="group" aria-label={m.icon_picker_sources()}>
    {#each ICON_FILTER_SOURCES as s (s)}
      {#if s === "all" || count(s) > 0}
        <button type="button" aria-pressed={source === s} onclick={() => (source = s)}>
          {sourceNames[s]()} <span class="n">{count(s)}</span>
        </button>
      {/if}
    {/each}
    {@render extra?.()}
  </div>
  <div class="row">
    <input
      class="search"
      type="search"
      bind:value={query}
      placeholder={m.icon_picker_search()}
      aria-label={m.icon_picker_search()}
      autocomplete="off"
    />
    <label class="select" for={id + "-sort"}>
      <span class="sr-only">{m.icon_browser_sort()}</span>
      <select id={id + "-sort"} bind:value={sort}>
        {#each ICON_SORTS as s (s)}<option value={s}>{sortNames[s]()}</option>{/each}
      </select>
    </label>
    <label class="select" for={id + "-kind"}>
      <span class="sr-only">{m.icon_browser_kind()}</span>
      <select id={id + "-kind"} bind:value={kind}>
        {#each ICON_KINDS as k (k)}<option value={k}>{kindNames[k]()}</option>{/each}
      </select>
    </label>
  </div>
  {#if shown.length === 0}
    <p class="hint">
      {query.trim()
        ? m.icon_picker_no_match({ query })
        : source === "uploads"
          ? m.icon_picker_no_uploads()
          : m.icon_picker_empty()}
    </p>
  {:else}
    <IconGrid icons={shown} {selected} {onpick} />
  {/if}
</div>

<style>
  .browser {
    display: grid;
    gap: 0.6rem;
  }
  .chips {
    display: flex;
    gap: 0.35rem;
    overflow-x: auto;
    scrollbar-width: none;
    padding-block: 2px;
  }
  .chips :global(button) {
    flex: none;
    min-height: var(--hit-target);
    padding: 0 0.85rem;
    border: 1px solid var(--border-subtle);
    border-radius: 999px;
    background: var(--bg-surface);
    color: var(--text-primary);
    font-size: 0.9rem;
  }
  .chips :global(button[aria-pressed="true"]) {
    background: var(--accent-kit);
    border-color: var(--accent-kit);
    color: var(--text-on-accent);
  }
  .n {
    opacity: 0.75;
    font-size: 0.8rem;
  }
  .row {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto auto;
    gap: 0.4rem;
  }
  @media (max-width: 479px) {
    .row {
      grid-template-columns: 1fr 1fr;
    }
    .search {
      grid-column: 1 / -1;
    }
  }
  .search,
  select {
    min-height: var(--hit-target);
    width: 100%;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
    background: var(--bg-surface);
    color: var(--text-primary);
    padding: 0.4rem 0.6rem;
    font-size: 1rem;
  }
  .select {
    display: flex;
    min-width: 0;
  }
  .hint {
    color: var(--text-secondary);
    font-size: 0.9rem;
  }
  .sr-only {
    position: absolute;
    width: 1px;
    height: 1px;
    overflow: hidden;
    clip-path: inset(50%);
    white-space: nowrap;
  }
</style>
