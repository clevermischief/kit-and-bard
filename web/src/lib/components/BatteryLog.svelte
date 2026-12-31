<script lang="ts">
  // The short battery log: 5% steps, charging, turned off and on, each day's low and high.
  import type { Stretch } from "../battery-curve";
  import { byDay, milestones, type Milestone } from "../battery-milestones";
  import { relativeDay } from "../history";
  import { m } from "../paraglide/messages.js";
  import { getLocale } from "../paraglide/runtime.js";

  let { stretches }: { stretches: readonly Stretch[] } = $props();
  const time = new Intl.DateTimeFormat(getLocale(), { timeStyle: "short" });
  const days = new Intl.DateTimeFormat(getLocale(), {
    weekday: "long",
    month: "short",
    day: "numeric",
  });
  let groups = $derived(byDay(milestones(stretches)));

  const labels: Record<Milestone["kind"], (level: { level: string }) => string> = {
    down: m.battery_m_down,
    up: m.battery_m_up,
    charge_start: m.battery_m_charge_start,
    charge_stop: m.battery_m_charge_stop,
    off: m.battery_m_off,
    on: m.battery_m_on,
    low: m.battery_m_low,
    high: m.battery_m_high,
  };
  function dayTitle(day: string): string {
    const relative = relativeDay(day, new Date());
    return relative === "today"
      ? m.history_today()
      : relative === "yesterday"
        ? m.heard_yesterday()
        : days.format(new Date(`${day}T12:00:00`));
  }
</script>

<section class="log" aria-labelledby="battery-log-title">
  <h4 id="battery-log-title">{m.battery_log_title()}</h4>
  {#if groups.length === 0}<p class="muted">{m.battery_log_empty()}</p>{/if}
  {#each groups as group (group.day)}
    <h5>{dayTitle(group.day)}</h5>
    <ol>
      {#each group.lines as line, i (`${line.at}-${line.kind}-${i}`)}
        <li class={line.kind}>
          <time datetime={new Date(line.at).toISOString()}>
            {line.about ? m.battery_about({ time: time.format(line.at) }) : time.format(line.at)}
          </time>
          <span>{labels[line.kind]({ level: String(line.level) })}</span>
          {#each line.marks.filter((mark) => mark !== line.kind) as mark (mark)}<span class="mark">
              {mark === "low" ? m.battery_mark_low() : m.battery_mark_high()}
            </span>{/each}
        </li>
      {/each}
    </ol>
  {/each}
</section>

<style>
  .log {
    display: grid;
    gap: 0.25rem;
    margin-top: 1rem;
  }
  h4 {
    font-weight: 650;
  }
  h5 {
    margin-top: 0.5rem;
    font-size: 0.85rem;
    font-weight: 650;
    color: var(--text-secondary);
  }
  ol {
    display: grid;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
    background: var(--bg-surface);
    overflow: hidden;
  }
  li {
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    gap: 0.25rem 0.75rem;
    padding: 0.45rem 0.75rem;
    border-top: 1px solid var(--border-subtle);
    font-size: 0.875rem;
  }
  li:first-child {
    border-top: 0;
  }
  time {
    min-width: 6.5rem;
    color: var(--text-secondary);
    font-variant-numeric: tabular-nums;
  }
  .charge_start span,
  .charge_stop span,
  .up span {
    color: var(--status-ok);
  }
  .low span:not(.mark),
  .high span:not(.mark) {
    font-weight: 650;
  }
  .mark {
    padding: 0 0.45rem;
    border-radius: 999px;
    border: 1px solid var(--border-subtle);
    color: var(--text-secondary);
    font-size: 0.75rem;
  }
  .muted {
    color: var(--text-secondary);
    font-size: 0.85rem;
  }
</style>
