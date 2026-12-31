<script lang="ts">
  import { onMount } from "svelte";
  import { m } from "../paraglide/messages.js";
  import { getBatteryConfig, saveBatteryConfig } from "../battery";
  import type { BatteryConfig } from "../api/types.gen";

  let config = $state<BatteryConfig | null>(null);
  let enabled = $state(true);
  let days = $state<number | undefined>(365);
  let confirmed = $state(false);
  let failed = $state(false);
  let saved = $state(false);
  let busy = $state(false);
  const controller = new AbortController();
  const shorter = $derived(config !== null && days !== undefined && days < config.retention_days);
  const valid = $derived(days !== undefined && Number.isInteger(days) && days >= 1 && days <= 3650);

  async function load() {
    busy = true;
    failed = false;
    saved = false;
    try {
      config = await getBatteryConfig(controller.signal);
      enabled = config.enabled;
      days = config.retention_days;
      confirmed = false;
    } catch {
      if (!controller.signal.aborted) failed = true;
    } finally {
      busy = false;
    }
  }

  async function save(event: SubmitEvent) {
    event.preventDefault();
    if (!config || !valid || days === undefined || busy || (shorter && !confirmed)) return;
    busy = true;
    failed = false;
    saved = false;
    try {
      config = await saveBatteryConfig(
        { revision: config.revision, enabled, retention_days: days, card_context: false },
        confirmed,
        controller.signal,
      );
      saved = true;
      confirmed = false;
    } catch {
      if (!controller.signal.aborted) failed = true;
    } finally {
      busy = false;
    }
  }

  onMount(() => {
    void load();
    return () => controller.abort();
  });
</script>

<section aria-labelledby="battery-settings-title" class="grid gap-3">
  <h3 id="battery-settings-title" class="font-semibold">{m.battery_settings_title()}</h3>
  <p class="text-sm text-muted">{m.battery_settings_help()}</p>
  {#if config}
    <form
      onsubmit={save}
      oninput={() => {
        confirmed = false;
        saved = false;
      }}
      class="grid gap-3"
    >
      <label>
        <input type="checkbox" bind:checked={enabled} disabled={busy} />
        {m.battery_enabled()}
      </label>
      <label>
        {m.battery_retention()}
        <input
          type="number"
          min="1"
          max="3650"
          step="1"
          required
          bind:value={days}
          disabled={busy}
        />
      </label>
      {#if shorter}
        <p role="alert">{m.battery_retention_warning()}</p>
        <label>
          <input
            type="checkbox"
            bind:checked={confirmed}
            disabled={busy}
            oninput={(event) => event.stopPropagation()}
          />
          {m.battery_confirm()}
        </label>
      {/if}
      <button
        class="rounded border border-border px-3 py-2 justify-self-start"
        disabled={busy || !valid || (shorter && !confirmed)}
      >
        {m.battery_settings_save()}
      </button>
    </form>
    {#if saved}<p role="status">{m.battery_settings_saved()}</p>{/if}
  {/if}
  {#if failed}<p role="alert">{m.battery_settings_failed()}</p>{/if}
  <button
    class="rounded border border-border px-3 py-2 justify-self-start"
    disabled={busy}
    onclick={load}
  >
    {m.battery_settings_reload()}
  </button>
</section>

<style>
  input[type="number"] {
    width: 6rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-sm);
    padding: 0.4rem;
    background: var(--bg-surface);
    color: var(--text-primary);
  }
</style>
