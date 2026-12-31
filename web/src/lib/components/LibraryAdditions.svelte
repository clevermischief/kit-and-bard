<script lang="ts">
  import type { LibraryAddition } from "../api/types.gen";
  import { m } from "../paraglide/messages.js";
  import { getLocale } from "../paraglide/runtime.js";

  let { additions }: { additions: LibraryAddition[] } = $props();
  const dates = new Intl.DateTimeFormat(getLocale(), { dateStyle: "medium", timeStyle: "short" });
  function summary(item: LibraryAddition) {
    const values = { count: String(item.count), date: dates.format(item.at) };
    return item.first_seen
      ? m.library_quarantine_first_seen_count(values)
      : m.library_quarantine_added_count(values);
  }
</script>

{#if additions[0]}
  <details>
    <summary>{m.library_quarantine_activity()} <span>{summary(additions[0])}</span></summary>
    <ul>
      {#each additions as item (JSON.stringify([item.at, item.first_seen]))}<li>
          {summary(item)}
        </li>{/each}
    </ul>
  </details>
{/if}

<style>
  details {
    margin-bottom: 0.75rem;
    font-size: 0.875rem;
  }
  summary {
    cursor: pointer;
    padding-block: 0.6rem;
  }
  span {
    color: var(--text-secondary);
    margin-inline-start: 0.5rem;
  }
  ul {
    padding-inline-start: 1.25rem;
  }
</style>
