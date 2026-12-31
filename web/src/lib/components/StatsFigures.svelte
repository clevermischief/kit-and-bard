<script lang="ts">
  // The figures of one period. Total time can be read in minutes, hours or days; the
  // choice stays in this browser.
  import { m } from "../paraglide/messages.js";
  import type { ListeningReport } from "../api/types.gen";
  import { formatDay, timeParts, type TimePart, type TimeUnit } from "../listening-period";
  import { regionalLocale } from "../time-format";

  let { report }: { report: ListeningReport } = $props();
  const KEY = "kb-listening-unit",
    units: [TimeUnit, () => string][] = [
      ["minutes", m.stats_minutes],
      ["hours", m.stats_hours],
      ["days", m.stats_days],
    ];
  function savedUnit(): TimeUnit {
    try {
      return units.find(([name]) => name === localStorage.getItem(KEY))?.[0] ?? "hours";
    } catch {
      return "hours";
    }
  }
  let unit = $state<TimeUnit>(savedUnit());
  const numbers = new Intl.NumberFormat(regionalLocale());

  function choose(next: TimeUnit) {
    unit = next;
    try {
      localStorage.setItem(KEY, next);
    } catch {
      /* a browser without storage forgets the choice */
    }
  }

  interface Tile {
    label: string;
    parts: TimePart[];
    hint: string;
  }
  const plain = (value: number): TimePart[] => [{ value: numbers.format(value), unit: "" }];
  let tiles = $derived<Tile[]>([
    { label: m.stats_finished(), parts: plain(report.finished), hint: m.stats_finished_hint() },
    { label: m.stats_chapters(), parts: plain(report.chapters), hint: m.stats_chapters_hint() },
    {
      label: m.stats_listened(),
      parts: [
        {
          value: numbers.format(report.days_listened),
          unit: m.stats_of_days({ total: report.days_counted }),
        },
      ],
      hint: report.running ? m.stats_so_far() : "",
    },
    {
      label: m.stats_average(),
      parts: timeParts(report.average_ms),
      hint: m.stats_average_hint({ days: report.days_counted }),
    },
    {
      label: m.stats_longest(),
      parts: timeParts(report.top_day?.milliseconds ?? 0),
      hint: report.top_day
        ? formatDay(report.top_day.day, { weekday: "long", day: "numeric", month: "short" })
        : "",
    },
    {
      label: m.stats_row(),
      parts: plain(report.days_in_a_row),
      hint: report.row_running ? m.stats_row_running() : report.running ? "" : m.stats_row_past(),
    },
    { label: m.stats_cards(), parts: plain(report.cards), hint: m.stats_chapters_hint() },
    { label: m.stats_sessions(), parts: plain(report.sessions), hint: m.stats_sessions_hint() },
  ]);
</script>

{#snippet figure(parts: TimePart[])}
  {#each parts as part, i (i)}
    <span>
      {part.value}{#if part.unit}<small>{part.unit}</small>{/if}
    </span>
  {/each}
{/snippet}

<div class="total">
  <p class="label">{m.stats_total()}</p>
  <p class="big">{@render figure(timeParts(report.milliseconds, unit))}</p>
  <div class="units" role="radiogroup" aria-label={m.stats_unit()}>
    {#each units as [value, name] (value)}<button
        type="button"
        role="radio"
        aria-checked={unit === value}
        class:chosen={unit === value}
        onclick={() => choose(value)}
      >
        {name()}
      </button>{/each}
  </div>
</div>
<dl>
  {#each tiles as tile (tile.label)}<div class="tile">
      <dt>{tile.label}</dt>
      <dd>{@render figure(tile.parts)}</dd>
      {#if tile.hint}<dd class="hint">{tile.hint}</dd>{/if}
    </div>{/each}
</dl>

<style>
  .total {
    padding: 1rem;
    border: 1px solid color-mix(in srgb, var(--accent-kit) 35%, var(--border-subtle));
    border-radius: var(--radius-md);
    background: color-mix(in srgb, var(--accent-kit) 10%, var(--bg-surface));
  }
  .label,
  dt {
    color: var(--text-secondary);
    font-size: 0.85rem;
    font-weight: 600;
  }
  .big {
    font-family: var(--font-heading);
    font-size: clamp(2rem, 11vw, 2.9rem);
    font-weight: 800;
    letter-spacing: -0.03em;
    line-height: 1.15;
  }
  .big span + span,
  dd span + span {
    margin-inline-start: 0.25em;
  }
  small {
    font-size: 0.55em;
    letter-spacing: 0;
    margin-inline-start: 0.12em;
  }
  .units {
    display: flex;
    flex-wrap: wrap;
    gap: 0.35rem;
    margin-top: 0.5rem;
  }
  .units button {
    min-height: var(--hit-target);
    padding: 0.3rem 0.9rem;
    border: 1px solid var(--border-subtle);
    border-radius: 999px;
    background: var(--bg-surface);
    font-size: 0.85rem;
    font-weight: 600;
  }
  .units .chosen {
    border-color: var(--accent-kit);
    background: var(--accent-kit);
    color: var(--text-on-accent);
  }
  dl {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(100%, 8.25rem), 1fr));
    gap: 0.6rem;
  }
  .tile {
    min-width: 0;
    padding: 0.8rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
    background: var(--bg-surface);
  }
  dd {
    font-family: var(--font-heading);
    font-size: 1.6rem;
    font-weight: 800;
    letter-spacing: -0.02em;
    line-height: 1.25;
    overflow-wrap: anywhere;
  }
  dd.hint {
    font-family: var(--font-body);
    color: var(--text-secondary);
    font-size: 0.85rem;
    font-weight: 400;
    letter-spacing: 0;
  }
  @media (min-width: 800px) {
    dl {
      grid-template-columns: repeat(4, 1fr);
    }
  }
</style>
