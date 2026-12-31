<script lang="ts">
  import { onMount } from "svelte";
  // The household timezone. Players keep their own clocks for alarms and day/night times;
  // this is for what Kit & Bard schedules: routines, battery reminders and quiet hours.
  import type { Choice } from "../api/types.gen";
  import { deviceTimezone, getTimezone, saveTimezone, timezoneNames } from "../timezone";
  import { m } from "../paraglide/messages.js";
  import Button from "./Button.svelte";

  let { available, expanded = false }: { available: boolean; expanded?: boolean } = $props();
  let open = $state(false);
  // A Settings page that holds only a few panels opens them; the toggle then loads them.
  onMount(() => {
    if (expanded) open = true;
  });
  let current = $state<Choice | null>(null);
  let chosen = $state("");
  let busy = $state(false),
    failed = $state(false),
    saved = $state(false);
  const names = timezoneNames();
  const device = deviceTimezone();

  async function load() {
    busy = true;
    failed = false;
    try {
      current = await getTimezone();
      chosen = current.timezone;
    } catch {
      failed = true;
    } finally {
      busy = false;
    }
  }

  async function save(event: SubmitEvent) {
    event.preventDefault();
    if (busy) return;
    busy = true;
    failed = false;
    saved = false;
    try {
      current = await saveTimezone(chosen);
      chosen = current.timezone;
      saved = true;
    } catch {
      failed = true;
    } finally {
      busy = false;
    }
  }
</script>

<details
  bind:open
  ontoggle={(event) => {
    if (available && event.currentTarget.open && !current && !busy) void load();
  }}
  class="rounded-xl border border-border bg-surface px-4"
>
  <summary class="min-h-11 cursor-pointer py-3 text-sm font-semibold">
    {m.timezone_heading()}
  </summary>
  {#if open && !available}<p class="mb-4 text-sm text-muted">{m.settings_connect_players()}</p>
  {:else if open}
    <form
      class="timezone"
      onsubmit={save}
      oninput={() => {
        saved = false;
      }}
    >
      <p class="hint">{m.timezone_help()}</p>
      {#if current}
        <label>
          {m.timezone_label()}
          <select aria-label={m.timezone_label()} bind:value={chosen}>
            <option value="">{m.timezone_server({ zone: current.server })}</option>
            {#if chosen && !names.includes(chosen)}<option value={chosen}>{chosen}</option>{/if}
            {#each names as name (name)}<option value={name}>{name}</option>{/each}
          </select>
        </label>
        <div class="actions">
          {#if device && chosen !== device}<Button
              variant="quiet"
              label={m.timezone_use_device({ zone: device })}
              onclick={() => {
                chosen = device;
                saved = false;
              }}
            />{/if}
          <Button type="submit" label={m.timezone_save()} pending={busy} />
          {#if saved}<span role="status">{m.timezone_saved()}</span>{/if}
        </div>
      {:else if busy}<p role="status">{m.timezone_loading()}</p>{/if}
      {#if failed}<p role="alert">{m.timezone_failed()}</p>{/if}
    </form>
  {/if}
</details>

<style>
  .timezone {
    display: grid;
    gap: 0.75rem;
    margin-bottom: 1rem;
  }
  label {
    display: grid;
    gap: 0.25rem;
    font-size: 0.875rem;
  }
  select {
    min-height: var(--hit-target);
    min-width: 0;
    max-width: 100%;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-sm);
    padding: 0 0.5rem;
    background: var(--bg-surface-raised);
    color: var(--text-primary);
  }
  .hint {
    color: var(--text-secondary);
    font-size: 0.875rem;
  }
  .actions {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.75rem;
  }
</style>
