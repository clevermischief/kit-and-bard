<script lang="ts">
  // Listen for one chapter or track of an open draft: the parent hears on this device
  // what will go on the card, and is told which copy is playing, their own file or Yoto's.
  // Audio that is on no card yet has no copy Yoto will play; the row says so.
  import { onDestroy } from "svelte";
  import { m } from "../paraglide/messages.js";
  import { draftListen } from "../builder-listen.svelte";
  import type { Row } from "../builder-session.svelte";
  import Button from "./Button.svelte";

  let { row }: { row: Row } = $props();
  const listen = draftListen();
  const source = $derived(listen.sourceOf(row));
  const active = $derived(listen.key === row.key);
  const hearing = $derived(active && (listen.state === "loading" || listen.state === "playing"));
  const key = $derived(row.key);
  onDestroy(() => {
    if (listen.key === key) listen.stop();
  });
</script>

{#if source !== ""}
  <div class="listen" role="group" aria-label={m.builder_library_listen({ title: row.item.title })}>
    <Button
      variant="quiet"
      icon={hearing ? "stop" : "play"}
      label={hearing ? m.builder_listen_stop() : m.builder_listen()}
      pending={active && listen.state === "loading"}
      onclick={() => void listen.toggle(row)}
    />
    {#if active && listen.state === "playing"}
      <span class="hint" role="status">
        {listen.source === "file" ? m.builder_listen_own() : m.builder_listen_yoto()}
      </span>
      <audio
        controls
        autoplay
        src={listen.url}
        onended={() => listen.stop()}
        onerror={() => listen.failed()}
      ></audio>
    {:else if active && listen.state === "later"}
      <span class="hint" role="status">{m.builder_listen_later()}</span>
    {:else if active && listen.state === "failed"}
      <span class="error" role="alert">{m.builder_library_listen_failed()}</span>
    {/if}
  </div>
{/if}

<style>
  .listen {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.25rem 0.75rem;
  }
  .hint {
    color: var(--text-secondary);
    font-size: 0.85rem;
  }
  .error {
    color: var(--status-error);
    font-size: 0.85rem;
  }
  audio {
    flex: 1 1 100%;
    width: 100%;
  }
</style>
