<script lang="ts">
  // When a key takes commands: always, or in weekly openings in the household's
  // timezone. An opening that ends before it starts runs past midnight.
  import type { Opening } from "../api/types.gen";
  import { clock, minutes } from "../api-keys";
  import { weekdayNames } from "../routine-labels";
  import { getLocale } from "../paraglide/runtime.js";
  import { m } from "../paraglide/messages.js";
  import Button from "./Button.svelte";

  let { schedule = $bindable(), max }: { schedule: Opening[]; max: number } = $props();
  const names = weekdayNames(getLocale());

  function setDay(index: number, day: number, on: boolean) {
    schedule = schedule.map((item, i) =>
      i === index ? { ...item, days: on ? item.days | (1 << day) : item.days & ~(1 << day) } : item,
    );
  }

  function setTime(index: number, field: "from" | "to", value: string) {
    const parsed = minutes(value);
    if (parsed === null) return;
    schedule = schedule.map((item, i) =>
      i === index ? { ...item, [field]: field === "from" ? Math.min(parsed, 1439) : parsed } : item,
    );
  }
</script>

<fieldset class="schedule">
  <legend>{m.keys_schedule()}</legend>
  {#if schedule.length === 0}<p class="hint">{m.keys_schedule_always()}</p>{/if}
  {#each schedule as opening, index (index)}
    <div class="opening">
      <div class="days">
        {#each names as name, day (day)}
          <label class="day">
            <input
              type="checkbox"
              checked={(opening.days & (1 << day)) !== 0}
              onchange={(event) => setDay(index, day, event.currentTarget.checked)}
            />{name}
          </label>
        {/each}
      </div>
      <label>
        {m.keys_schedule_from()}<input
          type="time"
          value={clock(opening.from)}
          onchange={(event) => setTime(index, "from", event.currentTarget.value)}
        />
      </label>
      <label>
        {m.keys_schedule_to()}<input
          type="time"
          value={clock(opening.to % 1440)}
          onchange={(event) => setTime(index, "to", event.currentTarget.value)}
        />
      </label>
      <Button
        variant="quiet"
        label={m.keys_schedule_remove()}
        onclick={() => (schedule = schedule.filter((_, i) => i !== index))}
      />
    </div>
  {/each}
  {#if schedule.length < max}
    <Button
      variant="quiet"
      icon="plus"
      label={m.keys_schedule_add()}
      onclick={() => (schedule = [...schedule, { days: 0b0011111, from: 7 * 60, to: 19 * 60 }])}
    />
  {/if}
  <p class="hint">{m.keys_schedule_help()}</p>
</fieldset>

<style>
  .schedule {
    display: grid;
    gap: 0.5rem;
    border: 0;
    padding: 0;
    margin: 0;
    min-width: 0;
  }
  legend {
    font-size: 0.875rem;
    margin-bottom: 0.35rem;
  }
  .opening {
    display: flex;
    flex-wrap: wrap;
    align-items: end;
    gap: 0.5rem;
    padding: 0.5rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-sm);
  }
  .days {
    display: flex;
    flex-wrap: wrap;
    gap: 0.25rem;
    flex: 1 1 100%;
  }
  .day {
    display: inline-flex;
    align-items: center;
    gap: 0.25rem;
    min-height: var(--hit-target);
    padding-inline: 0.4rem;
    font-size: 0.85rem;
  }
  label {
    display: grid;
    gap: 0.2rem;
    font-size: 0.85rem;
  }
  input[type="time"] {
    min-height: var(--hit-target);
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-sm);
    padding: 0 0.5rem;
    background: var(--bg-surface);
    color: var(--text-primary);
  }
  .hint {
    color: var(--text-secondary);
    font-size: 0.85rem;
  }
</style>
