<script lang="ts">
  // The twelve months to today, a square a day. Two half-year strips on a phone, so a
  // square stays big enough to tap; one strip where there is room.
  import { m } from "../paraglide/messages.js";
  import type { ListeningReport } from "../api/types.gen";
  import { addDays, formatDay, shader, timeText, weekColumns, weekday } from "../listening-period";

  let { report, onday }: { report: ListeningReport; onday: (day: string) => void } = $props();
  let grid: HTMLElement;
  let played = $derived(new Map(report.calendar.map((day) => [day.day, day])));
  let first = $derived.by(() => {
    const start = addDays(report.today, -364);
    return addDays(start, -weekday(start));
  });
  let weeks = $derived(weekColumns({ first, last: report.today }));
  let strips = $derived([weeks.slice(0, 27), weeks.slice(27)]);
  let shade = $derived(shader(report.calendar.map((day) => day.milliseconds)));
  let chosen = $state("");
  let selected = $derived(chosen >= first && chosen <= report.today ? chosen : report.today);
  const levels = [0, 1, 2, 3, 4];

  const recorded = (day: string) => report.tracked_from !== "" && day >= report.tracked_from;
  const month = (week: string[], i: number) => {
    const day = week.find((d) => d.endsWith("-01"));
    return day
      ? formatDay(day, { month: "short" })
      : i === 0 && week[0] && week[0].slice(8) < "15"
        ? formatDay(week[0], { month: "short" })
        : "";
  };
  function describe(day: string): string {
    const total = played.get(day);
    if (!total) return recorded(day) ? m.stats_day_none() : m.stats_not_recorded();
    return `${timeText(total.milliseconds)} · ${total.cards === 1 ? m.stats_day_cards_one() : m.stats_day_cards({ count: total.cards })}`;
  }
  function key(event: KeyboardEvent) {
    const by = { ArrowUp: -1, ArrowDown: 1, ArrowLeft: -7, ArrowRight: 7 }[event.key];
    if (!by) return;
    event.preventDefault();
    const next = addDays(selected, by);
    if (next < first || next > report.today) return;
    chosen = next;
    grid.querySelector<HTMLElement>(`[data-day="${next}"]`)?.focus();
  }
</script>

<section class="surface" aria-labelledby="stats-calendar">
  <div class="heading">
    <h3 id="stats-calendar">{m.stats_calendar()}</h3>
    <span>
      {report.calendar.length === 1
        ? m.review_calendar_days_one()
        : m.review_calendar_days({ days: report.calendar.length })}
    </span>
  </div>
  <!-- svelte-ignore a11y_no_noninteractive_element_interactions (arrow keys move between the day buttons inside) -->
  <div
    class="strips"
    role="group"
    aria-labelledby="stats-calendar"
    bind:this={grid}
    onkeydown={key}
  >
    {#each strips as strip, part (part)}
      <div class="strip" style:--weeks={strip.length}>
        {#each strip as week, i (week.join())}
          <span class="month" aria-hidden="true">{month(week, i)}</span>
          {#each week as day, row (row)}
            {#if day}<button
                type="button"
                class="day"
                class:unknown={!recorded(day)}
                class:selected={day === selected}
                data-day={day}
                data-level={shade(played.get(day)?.milliseconds ?? 0)}
                tabindex={day === selected ? 0 : -1}
                aria-label={`${formatDay(day, { weekday: "long", day: "numeric", month: "long", year: "numeric" })}: ${describe(day)}`}
                aria-pressed={day === selected}
                onclick={() => (chosen = day)}
              ></button>{:else}<span></span>{/if}
          {/each}
        {/each}
      </div>
    {/each}
  </div>
  <p class="legend">
    <span class="day unknown" aria-hidden="true"></span>{m.stats_not_recorded()}<span class="push">
      {m.stats_less()}
    </span>{#each levels as level (level)}<span class="day" data-level={level} aria-hidden="true"
      ></span>{/each}<span>{m.stats_more()}</span>
  </p>
  <p class="tip" aria-live="polite">
    <span>
      <b>{formatDay(selected, { weekday: "long", day: "numeric", month: "short" })}</b> · {describe(
        selected,
      )}
    </span>
    {#if played.has(selected)}<button type="button" onclick={() => onday(selected)}>
        {m.stats_open_day()}
      </button>{/if}
  </p>
</section>

<style>
  .surface {
    padding: 1rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
    background: var(--bg-surface);
  }
  .heading {
    display: flex;
    flex-wrap: wrap;
    justify-content: space-between;
    align-items: baseline;
    gap: 0.25rem 1rem;
    margin-bottom: 0.5rem;
  }
  h3 {
    font-family: var(--font-heading);
    font-weight: 700;
  }
  .heading span,
  .legend {
    color: var(--text-secondary);
    font-size: 0.85rem;
  }
  .strips {
    display: grid;
    gap: 0.75rem;
  }
  .strip {
    display: grid;
    grid-auto-flow: column;
    grid-template-rows: 1.3rem repeat(7, auto);
    grid-template-columns: repeat(var(--weeks), minmax(0, 1fr));
    gap: 2px;
  }
  .month {
    width: 0;
    white-space: nowrap;
    color: var(--text-secondary);
    font-size: var(--font-size-min);
    line-height: 1;
  }
  .day {
    display: block;
    width: 100%;
    min-width: 0;
    min-height: 0;
    padding: 0;
    aspect-ratio: 1;
    border-radius: 2px;
    background: var(--bg-surface-raised);
  }
  .day[data-level="1"] {
    background: color-mix(in srgb, var(--accent-kit) 28%, var(--bg-surface));
  }
  .day[data-level="2"] {
    background: color-mix(in srgb, var(--accent-kit) 52%, var(--bg-surface));
  }
  .day[data-level="3"] {
    background: color-mix(in srgb, var(--accent-kit) 76%, var(--bg-surface));
  }
  .day[data-level="4"] {
    background: color-mix(in srgb, var(--accent-kit) 82%, var(--text-primary));
  }
  .day.unknown {
    background: transparent;
    box-shadow: inset 0 0 0 1px var(--border-subtle);
  }
  .day.selected {
    outline: 2px solid var(--accent-bard);
    outline-offset: 1px;
  }
  .legend {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.3rem;
    margin-top: 0.75rem;
  }
  .legend .day {
    width: 0.8rem;
  }
  .push {
    margin-inline-start: auto;
  }
  .tip {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 0.25rem 1rem;
    min-height: var(--hit-target);
    margin-top: 0.6rem;
    padding: 0.35rem 0.75rem;
    border-radius: var(--radius-sm);
    background: var(--bg-surface-raised);
    font-size: 0.9rem;
  }
  .tip button {
    min-height: var(--hit-target);
    color: var(--accent-kit);
    font-weight: 600;
    text-decoration: underline;
  }
  @media (min-width: 800px) {
    .strips {
      grid-template-columns: 27fr 26fr;
      gap: 2px;
    }
  }
</style>
