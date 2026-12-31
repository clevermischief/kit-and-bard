<script lang="ts">
  // One line on a player tile: the routine going there now, or its next start time today
  // with Skip. Nothing shows when the player has no routine left today. It reloads on a
  // routine event (refresh) and each minute, when start times come due.
  import { todaySchedule } from "../routine-today.svelte";
  import { active } from "../routines";
  import { statusLabel } from "../routine-labels";
  import { m } from "../paraglide/messages.js";
  import Button from "./Button.svelte";
  import Icon from "./Icon.svelte";

  let { player, refresh }: { player: string; refresh: number } = $props();
  const schedule = todaySchedule(
    () => player,
    () => refresh,
  );
  const going = $derived(schedule.planned.find((p) => active(p.status)));
  const next = $derived(schedule.planned.find((p) => p.status === "upcoming"));
</script>

{#if schedule.failed}<p role="status">{m.routines_failed()}</p>{/if}
{#if schedule.actionFailed}<p role="alert">{m.routine_detail_command_failed()}</p>{/if}

{#if going}
  <div class="today going">
    <Icon name="routine" />
    <span class="copy">
      {m.routine_today_going({ name: going.name, status: statusLabel(going.status) })}
    </span>
    {#if going.run_id}<Button
        variant="quiet"
        label={m.routine_cancel_run()}
        pending={schedule.busy}
        onclick={() => void schedule.act(going)}
      />{/if}
  </div>
{:else if next}
  <div class="today">
    <Icon name="routine" />
    <span class="copy">
      {m.routine_today_next({ name: next.name, time: schedule.clock.format(next.start_at) })}
    </span>
    <Button
      variant="quiet"
      label={m.routine_skip_tonight()}
      pending={schedule.busy}
      onclick={() => void schedule.act(next)}
    />
  </div>
{/if}

<style>
  .today {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    padding: 0.25rem 0.5rem 0.25rem 0.75rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
    color: var(--text-secondary);
    font-size: 0.85rem;
  }
  .today.going {
    border-color: var(--accent-kit);
    color: var(--text-primary);
  }
  .today :global(svg) {
    flex: none;
    color: var(--accent-kit);
  }
  .copy {
    flex: 1;
    min-width: 0;
    overflow-wrap: anywhere;
  }
</style>
