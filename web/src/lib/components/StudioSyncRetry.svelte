<script lang="ts">
  import { m } from "../paraglide/messages.js";
  import { getLibrary } from "../library";
  import Button from "./Button.svelte";
  import Notice from "./Notice.svelte";

  let busy = $state(false),
    synced = $state(false),
    failed = $state(false);

  async function retry() {
    busy = true;
    try {
      synced = (await getLibrary(true)).status === "ready";
      failed = !synced;
    } catch {
      failed = true;
    } finally {
      busy = false;
    }
  }
</script>

{#if synced}
  <Notice tone="ok">{m.studio_synced()}</Notice>
{:else}
  <Notice tone="error">
    <span>{m.studio_sync_retry()}</span>
    {#if failed}<span>{m.library_sync_failed()}</span>{/if}
    <Button label={m.library_sync()} pending={busy} onclick={() => void retry()} />
  </Notice>
{/if}
