<script lang="ts">
  // One title of a connected service in the picker: its cover through this server,
  // its title, series, authors and length. A title the service says is unavailable is marked in
  // words and cannot be picked. Nothing here fetches or plays the title's sound.
  import type { ServiceItem } from "../api/types.gen";
  import { m } from "../paraglide/messages.js";
  import { lengthLabel } from "../service-labels";
  import Icon from "./Icon.svelte";

  let {
    item,
    pending = false,
    disabled = false,
    onpick,
  }: { item: ServiceItem; pending?: boolean; disabled?: boolean; onpick: () => void } = $props();
  let broken = $state(false); // the cover did not load: the plain mark stands in
  const length = $derived(lengthLabel(item));
</script>

<li>
  <!-- The row's own words are its name: a screen reader hears the title, series, authors, length and any mark. -->
  <button
    type="button"
    class="row"
    class:unavailable={!item.available}
    disabled={!item.available || disabled}
    aria-busy={pending || undefined}
    onclick={onpick}
  >
    {#if item.cover_url && !broken}<img
        class="cover"
        src={item.cover_url}
        alt=""
        loading="lazy"
        onerror={() => (broken = true)}
      />
    {:else}<span class="cover blank" aria-hidden="true"><Icon name="music" /></span>{/if}
    <span class="about">
      <span class="title">{item.title}</span>
      {#if item.series}<span class="meta">{item.series}</span>{/if}
      {#if item.authors.length}<span class="meta">{item.authors.join(", ")}</span>{/if}
      {#if length}<span class="meta">{length}</span>{/if}
      {#if !item.available}
        <span class="mark"><Icon name="alert" />{m.services_unavailable_mark()}</span>
        {#if item.reason}<span class="meta">{item.reason}</span>{/if}
      {/if}
    </span>
    {#if item.available}<span class="go" aria-hidden="true">
        {#if pending}<span class="spinner"></span>{:else}<Icon name="plus" />{/if}
      </span>{/if}
  </button>
</li>

<style>
  .row {
    display: grid;
    grid-template-columns: 3.25rem minmax(0, 1fr) auto;
    align-items: center;
    gap: 0.75rem;
    width: 100%;
    min-height: var(--hit-target);
    padding: 0.45rem 0.6rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
    background: var(--bg-surface);
    color: var(--text-primary);
    text-align: start;
  }
  .row:not(:disabled) {
    cursor: pointer;
  }
  .row:not(:disabled):hover,
  .row:not(:disabled):focus-visible {
    border-color: var(--accent-kit);
  }
  .row.unavailable {
    background: var(--bg-surface-raised);
  }
  .cover {
    width: 3.25rem;
    height: 3.25rem;
    object-fit: cover;
    border-radius: var(--radius-sm);
    background: var(--bg-surface-raised);
  }
  .blank {
    display: grid;
    place-items: center;
    color: var(--text-secondary);
  }
  .unavailable .cover {
    opacity: 0.55;
  }
  .about {
    display: grid;
    gap: 0.1rem;
    min-width: 0;
  }
  .title {
    font-weight: 600;
    overflow-wrap: anywhere;
  }
  .unavailable .title {
    color: var(--text-secondary);
  }
  .meta {
    color: var(--text-secondary);
    font-size: 0.8rem;
    overflow-wrap: anywhere;
  }
  .mark {
    display: inline-flex;
    align-items: center;
    gap: 0.3rem;
    color: var(--text-primary);
    font-size: 0.8rem;
    font-weight: 600;
  }
  .mark :global(svg) {
    color: var(--status-warn);
  }
  .go {
    display: grid;
    place-items: center;
    color: var(--accent-kit);
  }
  .spinner {
    width: 1.1em;
    height: 1.1em;
    border: 2px solid currentColor;
    border-inline-end-color: transparent;
    border-radius: 50%;
    animation: turn 0.8s linear infinite;
  }
  @keyframes turn {
    to {
      transform: rotate(1turn);
    }
  }
</style>
