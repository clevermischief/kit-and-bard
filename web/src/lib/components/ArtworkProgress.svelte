<script lang="ts">
  import { onMount } from "svelte";
  import { getArtworkStatus } from "../artwork";
  import type { ArtworkStatus } from "../api/types.gen";
  import { m } from "../paraglide/messages.js";
  // always: show the line even once every picture is saved (Server details); otherwise only while copying.
  let { always = false }: { always?: boolean } = $props();
  let status = $state<ArtworkStatus | null>(null);
  onMount(() => {
    let closed = false,
      busy = false;
    const load = async () => {
      if (busy || closed) return;
      busy = true;
      try {
        const next = await getArtworkStatus();
        if (!closed) status = next;
      } catch {
        /* Cache progress is optional; the library remains usable. */
      } finally {
        busy = false;
      }
    };
    void load();
    const timer = setInterval(() => {
      void load();
    }, 5000);
    return () => {
      closed = true;
      clearInterval(timer);
    };
  });
</script>

{#if status && (always || status.indexing || status.ready < status.registered || status.failed > 0)}
  <p class="artwork-progress" role="status">
    {m.artwork_cache_progress({ ready: String(status.ready), total: String(status.registered) })}
    {#if status.indexing}{m.artwork_card_progress({
        done: String(status.cards_done),
        total: String(status.cards_total),
      })}{/if}
    {#if status.failed > 0}{m.artwork_cache_failed({ count: String(status.failed) })}{/if}
  </p>
{/if}

<style>
  .artwork-progress {
    padding: 0.65rem 0.8rem;
    margin-bottom: 1rem;
    font-size: 0.8rem;
    color: var(--text-secondary);
    background: var(--bg-surface-raised);
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-sm);
  }
</style>
