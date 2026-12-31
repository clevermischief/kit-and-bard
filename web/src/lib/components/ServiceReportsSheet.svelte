<script lang="ts">
  // Listening reports for one connected service: off until the parent turns them on.
  // Who is who matches each household listener profile to the same person at the service;
  // a play with no one known goes to a default listener or is not reported. Count chapters
  // heard while offline is the parent's decision too, off until turned on. Reports follow
  // Activity's Who listened and go only to this service, never anywhere else.
  import { onMount } from "svelte";
  import type { Listener, ServiceConnection, ServiceReportsView } from "../api/types.gen";
  import { getReports, saveReports } from "../connected-services";
  import { getListeners } from "../listeners";
  import { m } from "../paraglide/messages.js";
  import { reasonLabel } from "../service-labels";
  import Button from "./Button.svelte";
  import Notice from "./Notice.svelte";
  import Sheet from "./Sheet.svelte";

  let { service, onclose }: { service: ServiceConnection; onclose: () => void } = $props();
  const id = $props.id();
  let view = $state<ServiceReportsView | null>(null),
    profiles = $state<Listener[]>([]);
  let who = $state<Record<number, string>>({});
  let failed = $state(false),
    saving = $state(false),
    saved = $state(false),
    saveFailed = $state(false);

  onMount(() => {
    let live = true;
    void Promise.all([
      getReports(service.id),
      getListeners().catch(() => ({ listeners: [], cards: [] })),
    ]).then(
      ([reports, household]) => {
        if (!live) return;
        view = reports;
        profiles = household.listeners;
        who = Object.fromEntries(
          reports.settings.who.map((match) => [match.profile, match.listener]),
        );
      },
      () => {
        failed = true;
      },
    );
    return () => {
      live = false;
    };
  });

  async function save() {
    if (!view) return;
    saving = true;
    saved = false;
    saveFailed = false;
    const matches = profiles
      .filter((p) => who[p.id])
      .map((p) => ({ profile: p.id, listener: who[p.id] ?? "" }));
    try {
      view.settings = await saveReports(service.id, { ...view.settings, who: matches });
      saved = true;
    } catch {
      saveFailed = true;
    } finally {
      saving = false;
    }
  }
</script>

<Sheet title={m.services_reports()} {onclose}>
  <div class="reports">
    <p class="hint">{m.reports_help({ name: service.name })}</p>
    {#if failed}<Notice tone="error">{m.reports_failed()}</Notice>
    {:else if !view}<p class="hint" role="status">{m.services_loading()}</p>
    {:else}
      <label class="choice">
        <input type="checkbox" bind:checked={view.settings.enabled} />
        <span class="copy">
          <span>{m.reports_enabled()}</span><span class="hint">{m.reports_enabled_help()}</span>
        </span>
      </label>
      {#if view.listeners_error}<Notice tone="warn">
          {m.reports_listeners_failed({ reason: reasonLabel(view.listeners_error) })}
        </Notice>
      {:else if view.listeners.length === 0}<p class="hint">{m.reports_listeners_none()}</p>{/if}
      <fieldset disabled={!view.settings.enabled}>
        <legend>{m.reports_who_title()}</legend>
        <p class="hint">{m.reports_who_help()}</p>
        {#if profiles.length === 0}<p class="hint">{m.reports_no_profiles()}</p>{/if}
        {#each profiles as profile (profile.id)}
          <label class="row">
            <span>{profile.name}</span>
            <select bind:value={who[profile.id]}>
              <option value={undefined}>{m.reports_who_none()}</option>
              {#each view.listeners as listener (listener.id)}<option value={listener.id}>
                  {listener.label}
                </option>{/each}
            </select>
          </label>
        {/each}
      </fieldset>
      <fieldset disabled={!view.settings.enabled}>
        <legend id={id + "-default"}>{m.reports_default_title()}</legend>
        <select aria-labelledby={id + "-default"} bind:value={view.settings.default_listener}>
          <option value="">{m.reports_default_none()}</option>
          {#each view.listeners as listener (listener.id)}<option value={listener.id}>
              {listener.label}
            </option>{/each}
        </select>
      </fieldset>
      <label class="choice">
        <input
          type="checkbox"
          bind:checked={view.settings.offline}
          disabled={!view.settings.enabled}
        />
        <span class="copy">
          <span>{m.reports_offline()}</span><span class="hint">{m.reports_offline_help()}</span>
        </span>
      </label>
      <div class="actions">
        <Button
          variant="primary"
          label={m.reports_save()}
          pending={saving}
          onclick={() => void save()}
        />
        {#if saved}<span class="ok" role="status">{m.reports_saved()}</span>{/if}
        {#if saveFailed}<span class="error" role="alert">{m.reports_save_failed()}</span>{/if}
      </div>
    {/if}
  </div>
</Sheet>

<style>
  .reports {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: 0.85rem;
  }
  .hint {
    color: var(--text-secondary);
    font-size: 0.85rem;
  }
  fieldset {
    display: grid;
    gap: 0.4rem;
    min-width: 0;
    border: 0;
    padding: 0;
    margin: 0;
  }
  fieldset:disabled {
    opacity: 0.6;
  }
  legend {
    padding: 0;
    font-family: var(--font-heading);
    font-size: 1.05rem;
    font-weight: 700;
  }
  .choice {
    display: flex;
    align-items: center;
    gap: 0.6rem;
    min-height: var(--hit-target);
  }
  .choice input {
    flex: none;
    width: 1.2rem;
    height: 1.2rem;
    accent-color: var(--accent-kit);
  }
  .copy {
    display: grid;
    gap: 0.1rem;
  }
  .row {
    display: grid;
    grid-template-columns: minmax(0, 1fr) minmax(0, 1.4fr);
    align-items: center;
    gap: 0.6rem;
  }
  select {
    min-height: var(--hit-target);
    min-width: 0;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
    background: var(--bg-surface);
    color: var(--text-primary);
    padding: 0.3rem 0.5rem;
    font-size: 1rem;
  }
  .actions {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.6rem;
  }
  .ok {
    color: var(--status-ok);
    font-size: 0.85rem;
    font-weight: 600;
  }
  .error {
    color: var(--status-error);
    font-size: 0.85rem;
  }
</style>
