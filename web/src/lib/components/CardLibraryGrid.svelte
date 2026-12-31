<script lang="ts">
  import type { BuilderAudio, BuilderLibrary, BuilderLibraryCard } from "../api/types.gen";
  import { duration } from "../builder";
  import { revisionCount } from "../card-history";
  import { m } from "../paraglide/messages.js";
  import Button from "./Button.svelte";
  import Icon from "./Icon.svelte";

  let {
    library,
    shown,
    uploads,
    query,
    mode,
    onopen,
    onrefresh,
  }: {
    library: BuilderLibrary;
    shown: BuilderLibraryCard[];
    uploads: BuilderAudio[];
    query: string;
    mode: "add" | "choose";
    onopen: (id: string) => void;
    onrefresh: () => void;
  } = $props();
</script>

{#if library.cards.length === 0 && uploads.length === 0 && !library.indexing}<p class="hint">
    {m.builder_library_empty()}
  </p>
{:else if !shown.length && !query.trim() && mode === "choose" && !library.indexing}<p class="hint">
    {m.card_history_no_matches()}
  </p>
{:else if shown.length === 0 && query.trim()}<p class="hint">
    {m.builder_library_no_match({ query })}
  </p>{/if}
<ul class="grid">
  {#if uploads.length && !query.trim()}
    <li>
      <button type="button" class="tile" onclick={() => onopen("uploads")}>
        <span class="cover blank" aria-hidden="true"><Icon name="music" /></span>
        <span class="name">{m.builder_library_uploads()}</span><span class="hint">
          {uploads.length === 1
            ? m.builder_library_upload_one()
            : m.builder_library_uploads_meta({ count: uploads.length })}
        </span>
      </button>
    </li>
  {/if}
  {#each shown as c (c.id)}
    <li>
      <button
        type="button"
        class="tile"
        class:locked={mode === "choose" && !c.editable}
        onclick={() => onopen(c.id)}
      >
        {#if c.cover_url}<img class="cover" src={c.cover_url} alt="" loading="lazy" />{:else}<span
            class="cover blank"
            aria-hidden="true"
          >
            <Icon name="music" />
          </span>{/if}
        <span class="name">{c.title || c.id}</span>
        <span class="hint">
          {c.archived
            ? m.card_history_archived()
            : m.builder_library_card_meta({
                chapters: c.chapters,
                duration: duration(c.seconds),
              })}
        </span>
        {#if mode === "choose"}<span class="hint">{revisionCount(c.revision_count)}</span>
          {#if c.changed_at || c.updated_at}<small>
              {new Date(c.changed_at || c.updated_at).toLocaleDateString()}
            </small>{/if}{/if}
      </button>
    </li>
  {/each}
</ul>
{#if !library.indexing}<div>
    <Button variant="quiet" icon="refresh" label={m.builder_reuse_refresh()} onclick={onrefresh} />
  </div>{/if}

<style>
  .grid {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(8.5rem, 1fr));
    gap: 0.75rem;
    list-style: none;
    margin: 0;
    padding: 0;
  }
  .tile {
    display: grid;
    gap: 0.3rem;
    width: 100%;
    padding: 0.4rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
    background: var(--bg-surface);
    color: var(--text-primary);
    text-align: start;
    cursor: pointer;
  }
  .tile:hover,
  .tile:focus-visible {
    border-color: var(--accent-kit);
  }
  .tile.locked {
    opacity: 0.6;
  }
  /* Uncropped, as the Library shows covers; a card without one keeps the card shape. */
  .cover {
    width: 100%;
    height: auto;
    border-radius: var(--radius-sm);
  }
  .cover.blank {
    aspect-ratio: 200 / 310;
  }
  .blank {
    display: grid;
    place-items: center;
    background: var(--bg-surface-raised);
    color: var(--text-secondary);
  }
  .name {
    font-weight: 600;
    font-size: 0.9rem;
    overflow-wrap: anywhere;
  }
  .hint {
    color: var(--text-secondary);
    font-size: 0.8rem;
  }
</style>
