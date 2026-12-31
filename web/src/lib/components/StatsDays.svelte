<script lang="ts">
  // The period day by day: a bar a day, or a bar a month once days would be too thin.
  import { m } from "../paraglide/messages.js";
  import type { ListeningReport } from "../api/types.gen";
  import { formatDay, monthTotals, timeText } from "../listening-period";

  let { report, onday }: { report: ListeningReport; onday: (day: string) => void } = $props();
  interface Bar {
    key: string;
    name: string;
    label: string;
    ms: number;
    day: string;
  }
  const DAYS = 62;

  function days(): Bar[] {
    const week = report.days.length <= 7;
    return report.days.map((day, i) => ({
      key: day.day,
      name: formatDay(day.day, { weekday: "long", day: "numeric", month: "long" }),
      ms: day.milliseconds,
      day: day.day,
      label: week
        ? formatDay(day.day, { weekday: "short" })
        : i % 7 === 0
          ? formatDay(day.day, { day: "numeric", month: "numeric" })
          : "",
    }));
  }
  function months(): Bar[] {
    return monthTotals(report.days).map((month) => ({
      key: month.day,
      name: formatDay(month.day, { month: "long", year: "numeric" }),
      label: formatDay(month.day, { month: "narrow" }),
      ms: month.milliseconds,
      day: "",
    }));
  }
  let byDay = $derived(report.days.length <= DAYS);
  let bars = $derived(byDay ? days() : months());
  let most = $derived(Math.max(1, ...bars.map((bar) => bar.ms)));
</script>

<section class="surface" aria-labelledby="stats-days">
  <div class="heading">
    <h3 id="stats-days">{byDay ? m.review_day_by_day() : m.stats_month_by_month()}</h3>
    {#if byDay}<span>{m.stats_days_hint()}</span>{/if}
  </div>
  <ol class="bars" class:few={bars.length <= 7} style:--bars={bars.length}>
    {#each bars as bar (bar.key)}
      {@const text = `${bar.name}: ${bar.ms ? timeText(bar.ms) : m.stats_day_none()}`}
      <li>
        {#if bar.day && bar.ms}<button
            type="button"
            aria-label={text}
            title={text}
            onclick={() => onday(bar.day)}
          >
            <span
              class="bar"
              class:most={bar.ms === most}
              style:height={`${(100 * bar.ms) / most}%`}
            ></span>
          </button>
        {:else}<span class="plain" role="img" aria-label={text} title={text}>
            <span
              class="bar"
              class:most={bar.ms === most}
              style:height={`${(100 * bar.ms) / most}%`}
            ></span>
          </span>{/if}
        <span class="label" aria-hidden="true">
          {bar.label}{#if bars.length <= 7}<small>{bar.ms ? timeText(bar.ms) : "–"}</small>{/if}
        </span>
      </li>
    {/each}
  </ol>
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
    margin-bottom: 0.75rem;
  }
  h3 {
    font-family: var(--font-heading);
    font-weight: 700;
  }
  .heading span {
    color: var(--text-secondary);
    font-size: 0.85rem;
  }
  .bars {
    list-style: none;
    padding: 0;
    display: grid;
    grid-template-columns: repeat(var(--bars), minmax(0, 1fr));
    gap: 2px;
  }
  .few {
    gap: 0.4rem;
  }
  button,
  .plain {
    display: flex;
    align-items: end;
    width: 100%;
    height: 8rem;
    border-bottom: 1px solid var(--border-subtle);
  }
  .bar {
    width: 100%;
    min-height: 2px;
    border-radius: 4px 4px 0 0;
    background: var(--accent-kit);
  }
  .bar.most {
    background: var(--accent-bard);
  }
  .label {
    display: block;
    margin-top: 0.3rem;
    text-align: center;
    font-size: var(--font-size-min);
    font-weight: 600;
    white-space: nowrap;
    overflow: visible;
  }
  .bars:not(.few) .label {
    width: 0;
    text-align: start;
  }
  small {
    display: block;
    white-space: normal;
    color: var(--text-secondary);
    font-size: var(--font-size-min);
    font-weight: 400;
    line-height: 1.2;
  }
</style>
