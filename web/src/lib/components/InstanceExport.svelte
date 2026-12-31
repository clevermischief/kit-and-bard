<script lang="ts">
  import { onMount } from "svelte";
  import { m } from "../paraglide/messages.js";
  import { createExport, getExportCatalog, sectionsFor } from "../instance-export";
  import type { ExportCatalog, ExportManifest } from "../api/types.gen";

  let { active = true }: { active?: boolean } = $props();

  let catalog = $state<ExportCatalog | null>(null);
  let scope = $state("combined");
  let selected = $state<string[]>([]);
  let busy = $state(false);
  let loading = $state(true);
  let failure = $state("");
  let manifest = $state<ExportManifest | null>(null);
  const controller = new AbortController();
  let exportController = $state<AbortController | null>(null);
  const visible = $derived(catalog ? sectionsFor(catalog, scope) : []);
  const included = $derived(
    manifest?.sections.filter((section) => section.status === "included") ?? [],
  );
  $effect(() => {
    if (!active) exportController?.abort();
  });

  function label(id: string): string {
    const labels: Record<string, () => string> = {
      "players.battery_settings": m.export_battery_settings,
      "players.battery": m.export_battery,
      "players.listeners": m.export_listeners,
      "players.card_ratings": m.export_card_ratings,
      "players.api_keys": m.export_api_keys,
      "players.settings": m.export_retention,
      "players.preferences": m.export_player_preferences,
      "players.remember_settings": m.export_remember_settings,
      "players.diagnostics": m.export_diagnostics,
      "shared.card_preferences": m.export_card_preferences,
      "shared.library": m.export_library,
      "players.history": m.export_history,
      "players.listening_days": m.export_listening_days,
      "players.listening_finishes": m.export_listening_finishes,
      "players.bookmarks": m.export_bookmarks,
    };
    return labels[id]?.() ?? id;
  }

  async function load() {
    loading = true;
    failure = "";
    try {
      catalog = await getExportCatalog(controller.signal);
      selected = catalog.sections.map((section) => section.id);
    } catch {
      if (!controller.signal.aborted) failure = "export_failed";
    } finally {
      loading = false;
    }
  }

  function changeScope() {
    selected = catalog ? sectionsFor(catalog, scope).map((section) => section.id) : [];
    manifest = null;
    failure = "";
  }

  async function download(event: SubmitEvent) {
    event.preventDefault();
    const sections = visible
      .filter((section) => selected.includes(section.id))
      .map((section) => section.id);
    if (busy || !active || sections.length === 0) return;
    busy = true;
    failure = "";
    manifest = null;
    const pending = new AbortController();
    exportController = pending;
    try {
      const result = await createExport({ scope, sections }, pending.signal);
      if (pending.signal.aborted || !active) return;
      const url = URL.createObjectURL(result.blob);
      const link = document.createElement("a");
      link.href = url;
      link.download = "kit-and-bard-instance-export.json";
      link.click();
      setTimeout(() => URL.revokeObjectURL(url), 1000);
      manifest = result.manifest;
    } catch (error) {
      if (!pending.signal.aborted)
        failure = error instanceof Error ? error.message : "export_failed";
    } finally {
      busy = false;
      exportController = null;
    }
  }

  onMount(() => {
    void load();
    return () => {
      controller.abort();
      exportController?.abort();
    };
  });
</script>

<section aria-labelledby="export-heading" class="grid gap-3">
  <h3 id="export-heading" class="font-semibold">{m.export_heading()}</h3>
  <p class="text-sm text-muted">{m.export_help()}</p>
  <p class="text-sm text-muted">{m.export_privacy()}</p>
  <p class="text-sm text-muted">{m.export_exclusions()}</p>
  {#if loading}<p role="status">{m.export_loading()}</p>{/if}
  {#if catalog}
    <form onsubmit={download} class="grid gap-3">
      <label for="instance-export-scope">{m.export_scope()}</label>
      <select id="instance-export-scope" bind:value={scope} onchange={changeScope} disabled={busy}>
        <option value="combined">{m.export_combined()}</option>
        <option value="settings">{m.export_settings_only()}</option>
        <option value="data">{m.export_data_only()}</option>
      </select>
      <fieldset class="grid gap-2" disabled={busy}>
        <legend class="font-semibold">{m.export_sections()}</legend>
        {#each visible as section (section.id)}
          <label class="flex items-start gap-2">
            <input
              type="checkbox"
              bind:group={selected}
              value={section.id}
              onchange={() => {
                manifest = null;
              }}
            />
            {label(section.id)}
          </label>
        {/each}
      </fieldset>
      <p class="text-sm text-muted">{m.export_module_help()}</p>
      <button
        class="rounded border border-border px-3 py-2 justify-self-start"
        disabled={busy || !visible.some((section) => selected.includes(section.id))}
      >
        {busy ? m.export_preparing() : m.export_download()}
      </button>
    </form>
  {/if}
  {#if failure}
    <p role="alert">
      {failure === "export_too_large"
        ? m.export_too_large()
        : failure === "export_busy"
          ? m.export_busy()
          : m.export_failed()}
    </p>
    {#if !catalog}<button
        class="rounded border border-border px-3 py-2 justify-self-start"
        onclick={load}
      >
        {m.export_retry()}
      </button>{/if}
  {/if}
  {#if manifest}
    <p role="status">{m.export_ready()}</p>
    <ul class="list-disc pl-5">
      {#each included as section (section.id)}<li>
          {m.export_count({ section: label(section.id), count: section.rows })}
        </li>{/each}
    </ul>
    <p class="text-sm text-muted">{m.export_manifest_help()}</p>
  {/if}
</section>

<style>
  select {
    max-width: 100%;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-sm);
    padding: 0.4rem;
    background: var(--bg-surface);
    color: var(--text-primary);
  }
  input[type="checkbox"] {
    margin-top: 0.3rem;
    flex-shrink: 0;
  }
</style>
