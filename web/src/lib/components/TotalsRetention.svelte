<script lang="ts">
  // How long daily totals and finished cards are kept, beside History's own setting.
  import { onMount } from "svelte";
  import { m } from "../paraglide/messages.js";
  import type { ListeningSettingsView } from "../api/types.gen";
  import { getListeningSettings, ListeningError, saveTotalsDays } from "../listening";

  let view = $state<ListeningSettingsView | null>(null);
  let value = $state<number | null>(null);
  let confirmed = $state(false),
    busy = $state(false),
    saved = $state(false);
  let problem = $state("");
  let days = $derived(view?.settings.totals_days ?? 0);
  let valid = $derived(
    view !== null &&
      value !== null &&
      Number.isInteger(value) &&
      value >= view.history_days &&
      value <= 3650,
  );
  let shortening = $derived(valid && value !== null && value < days);

  function show(next: ListeningSettingsView) {
    view = next;
    value = next.settings.totals_days;
    confirmed = false;
  }
  async function load() {
    busy = true;
    problem = "";
    saved = false;
    try {
      show(await getListeningSettings());
    } catch {
      problem = m.totals_failed();
    } finally {
      busy = false;
    }
  }
  async function save(event: SubmitEvent) {
    event.preventDefault();
    if (busy || !valid || value === null) return;
    busy = true;
    problem = "";
    saved = false;
    try {
      show(await saveTotalsDays(value, days, confirmed));
      saved = true;
    } catch (error) {
      problem =
        error instanceof ListeningError && error.message === "listening_settings_changed"
          ? m.totals_changed()
          : m.totals_failed();
    } finally {
      busy = false;
    }
  }
  onMount(() => {
    void load();
  });
</script>

<section aria-labelledby="totals-heading" class="grid gap-3">
  <h3 id="totals-heading" class="font-semibold">{m.totals_heading()}</h3>
  {#if view}
    <p class="text-sm text-muted">{m.totals_help({ days: view.default_days })}</p>
    <form
      onsubmit={save}
      class="grid gap-3"
      oninput={() => {
        confirmed = false;
        saved = false;
      }}
    >
      <label>
        {m.totals_days({ least: view.history_days })}
        <input
          type="number"
          min={view.history_days}
          max="3650"
          step="1"
          required
          bind:value
          disabled={busy}
        />
      </label>
      {#if shortening}
        <p role="alert">{m.totals_warning({ days: value ?? 0 })}</p>
        <label>
          <input
            type="checkbox"
            bind:checked={confirmed}
            disabled={busy}
            oninput={(event) => event.stopPropagation()}
          />
          {m.totals_confirm()}
        </label>
      {/if}
      <button
        class="rounded border border-border px-3 py-2 justify-self-start"
        disabled={busy || !valid || value === days || (shortening && !confirmed)}
      >
        {m.totals_save()}
      </button>
    </form>
    {#if saved}<p role="status">{m.totals_saved()}</p>{/if}
  {/if}
  {#if problem}<p role="alert">{problem}</p>
    <button
      class="rounded border border-border px-3 py-2 justify-self-start"
      disabled={busy}
      onclick={load}
    >
      {m.totals_reload()}
    </button>{/if}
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
