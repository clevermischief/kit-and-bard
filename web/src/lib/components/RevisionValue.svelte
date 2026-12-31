<script lang="ts">
  import RevisionValue from "./RevisionValue.svelte";
  import { m } from "../paraglide/messages.js";
  let {
    value,
    images,
    depth = 0,
  }: { value: unknown; images: Record<string, string>; depth?: number } = $props();
  const entries = $derived(
    value !== null && typeof value === "object" ? Object.entries(value) : [],
  );
</script>

{#if value === undefined}<span class="empty">{m.card_history_absent()}</span>
{:else if typeof value === "string"}
  {#if images[value]}<img src={images[value]} alt="" loading="lazy" />{/if}<span>
    {value || m.card_history_empty_text()}
  </span>
{:else if value !== null && typeof value === "object"}
  <details open={depth === 0}>
    <summary>
      {Array.isArray(value)
        ? m.card_history_items({ count: entries.length })
        : m.card_history_fields({ count: entries.length })}
    </summary>
    {#each entries as [key, item] (key)}
      <div class="field">
        <b>{Array.isArray(value) ? Number(key) + 1 : key}</b><RevisionValue
          value={item}
          {images}
          depth={depth + 1}
        />
      </div>
    {/each}
  </details>
{:else}<span>{String(value)}</span>{/if}

<style>
  .field {
    padding-inline-start: 0.55rem;
    margin-block: 0.2rem;
    border-inline-start: 1px solid var(--border-subtle);
  }
  b {
    display: block;
    font-size: 0.83em;
    color: var(--text-secondary);
  }
  summary {
    cursor: pointer;
  }
  img {
    display: block;
    max-width: 6rem;
    max-height: 7rem;
    object-fit: contain;
  }
  .empty {
    color: var(--text-secondary);
  }
</style>
