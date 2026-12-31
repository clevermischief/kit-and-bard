<script lang="ts">
  // Battery reminder times, the household's battery alert levels and quiet hours
  // for every alert.
  import { untrack } from "svelte";
  import type { Settings } from "../api/types.gen";
  import { clockValue, minutesOf, saveNotificationSettings, MAX_LEVELS } from "../notifications";
  import { m } from "../paraglide/messages.js";
  import Button from "./Button.svelte";

  let { settings, onsaved }: { settings: Settings; onsaved: (settings: Settings) => void } =
    $props();
  const initial = untrack(() => settings);
  let enabled = $state(initial.battery.enabled);
  let threshold = $state<number | undefined>(initial.battery.threshold);
  let evening = $state(clockValue(initial.battery.evening));
  let morning = $state(clockValue(initial.battery.morning));
  let levels = $state<(number | undefined)[]>([...initial.battery.levels]);
  let levelsValid = $derived(
    levels.every((l) => l !== undefined && Number.isInteger(l) && l >= 1 && l <= 99) &&
      new Set(levels).size === levels.length,
  );
  let quietStart = $state<number | undefined>(initial.quiet_start);
  let quietEnd = $state<number | undefined>(initial.quiet_end);
  let busy = $state(false),
    failed = $state(false),
    saved = $state(false);

  async function save(event: SubmitEvent) {
    event.preventDefault();
    const eveningMinutes = minutesOf(evening),
      morningMinutes = minutesOf(morning);
    if (
      busy ||
      eveningMinutes === null ||
      morningMinutes === null ||
      threshold === undefined ||
      quietStart === undefined ||
      quietEnd === undefined ||
      !levelsValid
    )
      return;
    busy = true;
    failed = false;
    saved = false;
    try {
      const next = await saveNotificationSettings({
        quiet_start: quietStart,
        quiet_end: quietEnd,
        battery: {
          enabled,
          threshold,
          evening: eveningMinutes,
          morning: morningMinutes,
          levels: levels.flatMap((l) => (l === undefined ? [] : [l])).sort((a, b) => b - a),
        },
      });
      saved = true;
      onsaved(next);
    } catch {
      failed = true;
    } finally {
      busy = false;
    }
  }
</script>

<form
  class="schedule"
  onsubmit={save}
  oninput={() => {
    saved = false;
  }}
>
  <h4>{m.notify_schedule()}</h4>
  <label class="check">
    <input type="checkbox" bind:checked={enabled} />
    {m.notify_battery_enabled()}
  </label>
  <div class="row">
    <label>
      {m.notify_battery_threshold()}<input
        type="number"
        min="5"
        max="95"
        step="5"
        required
        bind:value={threshold}
      />
    </label>
    <label>{m.notify_battery_evening()}<input type="time" required bind:value={evening} /></label>
    <label>{m.notify_battery_morning()}<input type="time" required bind:value={morning} /></label>
  </div>
  <p class="hint">{m.notify_battery_help()}</p>
  <fieldset class="levels">
    <legend>{m.notify_levels()}</legend>
    <div class="row">
      {#each levels as level, i (i)}
        <span class="level">
          <label>
            {m.notify_level_value()}<input
              type="number"
              min="1"
              max="99"
              required
              bind:value={levels[i]}
            />
          </label>
          <Button
            icon="close"
            iconOnly
            variant="quiet"
            label={m.notify_level_remove({ level: level ?? "" })}
            onclick={() => {
              levels.splice(i, 1);
              saved = false;
            }}
          />
        </span>
      {/each}
      {#if levels.length < MAX_LEVELS}<Button
          variant="quiet"
          label={m.notify_level_add()}
          onclick={() => {
            levels.push(undefined);
            saved = false;
          }}
        />{/if}
    </div>
    <p class="hint">{m.notify_levels_help()}</p>
    {#if !levelsValid}<p role="alert">{m.notify_level_invalid()}</p>{/if}
  </fieldset>
  <div class="row">
    <label>
      {m.notify_quiet_start()}<input
        type="number"
        min="0"
        max="23"
        required
        bind:value={quietStart}
      />
    </label>
    <label>
      {m.notify_quiet_end()}<input type="number" min="0" max="23" required bind:value={quietEnd} />
    </label>
  </div>
  <p class="hint">{m.notify_quiet_help()}</p>
  <div class="actions">
    <Button type="submit" label={m.notify_schedule_save()} pending={busy} />
    {#if saved}<span role="status">{m.notify_schedule_saved()}</span>{/if}
  </div>
  {#if failed}<p role="alert">{m.notify_schedule_failed()}</p>{/if}
</form>

<style>
  .schedule {
    display: grid;
    gap: 0.75rem;
    padding-top: 0.75rem;
    border-top: 1px solid var(--border-subtle);
  }
  h4 {
    font-weight: 650;
  }
  .row {
    display: flex;
    flex-wrap: wrap;
    gap: 0.75rem;
  }
  .row label {
    display: grid;
    gap: 0.25rem;
    font-size: 0.875rem;
  }
  .levels {
    display: grid;
    gap: 0.5rem;
    min-width: 0;
  }
  .levels legend {
    font-size: 0.875rem;
    font-weight: 600;
    margin-bottom: 0.25rem;
  }
  .level {
    display: inline-flex;
    align-items: flex-end;
    gap: 0.25rem;
  }
  .check {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    min-height: var(--hit-target);
  }
  input:not([type="checkbox"]) {
    min-height: var(--hit-target);
    width: 8rem;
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
    align-items: center;
    gap: 0.75rem;
  }
</style>
