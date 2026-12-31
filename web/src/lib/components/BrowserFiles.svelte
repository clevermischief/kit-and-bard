<script lang="ts">
  import { onMount } from "svelte";
  import { m } from "../paraglide/messages.js";
  import type { HostedStudioState } from "../hosted-studio/state";
  import { exportStudio, importStudio } from "../hosted-studio/archive";
  let { studio, ready }: { studio: HostedStudioState; ready: boolean } = $props();
  let busy = $state(false);
  let error = $state("");
  let picker = $state<HTMLInputElement>();
  async function run(action: () => Promise<void>) {
    if (busy) return;
    busy = true;
    error = "";
    try {
      await studio.exclusive(action);
    } catch (e) {
      error =
        e instanceof Error && e.message === "not_empty"
          ? m.hosted_not_empty()
          : m.hosted_file_failure();
    } finally {
      busy = false;
    }
  }
  async function download() {
    const url = URL.createObjectURL(await exportStudio(studio));
    const link = document.createElement("a");
    link.href = url;
    link.download = "studio.kbstudio";
    link.click();
    setTimeout(() => URL.revokeObjectURL(url), 60000);
  }
  function restore() {
    if (!picker) return;
    const file = picker.files?.[0];
    picker.value = "";
    if (file)
      void run(async () => {
        await importStudio(studio, file);
        location.reload();
      });
  }
  function clear() {
    if (window.confirm(m.hosted_clear_confirm()))
      void run(async () => {
        await studio.store.clear();
        location.reload();
      });
  }
  onMount(() => {
    const failed = () => {
      error = m.hosted_save_failed();
    };
    window.addEventListener("studio-storage-failure", failed);
    return () => window.removeEventListener("studio-storage-failure", failed);
  });
</script>

<div class="files">
  {#if !ready}
    <p role="alert">{m.hosted_unavailable()}</p>
  {:else}
    <details>
      <summary>{m.hosted_files()}</summary>
      <p>{m.hosted_files_help()}</p>
      <button disabled={busy} onclick={() => void run(download)}>{m.hosted_export()}</button>
      <button disabled={busy} onclick={() => picker?.click()}>{m.hosted_import()}</button>
      <input
        hidden
        type="file"
        accept=".kbstudio"
        bind:this={picker}
        onchange={restore}
        aria-label={m.hosted_import()}
      />
      <button disabled={busy} onclick={clear}>{m.hosted_clear()}</button>
    </details>
  {/if}
  {#if error}<p role="alert">{error}</p>{/if}
</div>

<style>
  .files {
    max-width: 72rem;
    margin: auto;
    padding: 0 1rem;
  }
  summary,
  button {
    cursor: pointer;
    min-height: var(--hit-target);
    padding: 0.6rem 0.4rem;
  }
  button {
    background: var(--bg-surface-raised);
    color: var(--text-primary);
    border: 1px solid var(--border-subtle);
    border-radius: 0.5rem;
    margin: 0 0.4rem 0.5rem 0;
  }
</style>
