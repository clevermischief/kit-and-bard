<script lang="ts">
  import { curvePath } from "../battery-curve";
  import { linePath } from "../battery-forecast";
  import { breakLabels } from "../battery-axis";
  import {
    clipPath,
    fleetAxis,
    levelAt,
    lineEnd,
    spreadLabels,
    type FleetLine,
    type FleetWindow,
  } from "../battery-fleet";
  import { m } from "../paraglide/messages.js";
  import { getLocale } from "../paraglide/runtime.js";
  import BatteryFleetPlot from "./BatteryFleetPlot.svelte";

  let {
    lines,
    win,
    paint,
    names,
    onchoose,
  }: {
    lines: readonly FleetLine[];
    win: FleetWindow;
    paint: ReadonlyMap<string, string>;
    names: ReadonlyMap<string, string>;
    onchoose: (id: string) => void;
  } = $props();

  const W = 1000;
  const when = new Intl.DateTimeFormat(getLocale(), {
    weekday: "short",
    hour: "numeric",
    minute: "2-digit",
  });
  const edge = new Intl.DateTimeFormat(getLocale(), { dateStyle: "short", timeStyle: "short" });
  const listed = new Intl.ListFormat(getLocale(), { style: "short", type: "unit" });

  let at = $state<number | null>(null);
  let fleet = $derived(fleetAxis(lines, win, W));
  let axis = $derived(fleet.axis);
  let scale = $derived(fleet.scale);
  let breakTexts = $derived(breakLabels(axis.breaks, getLocale()));
  let drawn = $derived(
    lines.map((line) => ({
      id: line.id,
      paths: line.stretches.map((s) => curvePath(s.knots, scale)),
      ahead: line.forecast ? linePath(clipPath(line.forecast.mid, win.to), scale) : "",
      end: lineEnd(line, win),
    })),
  );
  let labelled = $derived(drawn.filter((line) => line.end));
  let labelY = $derived(
    spreadLabels(
      labelled.map((line) => scale.y(line.end?.level ?? 0)),
      9,
      2,
      98,
    ),
  );

  // Each player's level at the cursor, in the colour of its line.
  let levels = $derived.by(() => {
    if (at === null) return [];
    const current = at;
    return lines.flatMap((line) => {
      const found = levelAt(line, current);
      const name = names.get(line.id) ?? "";
      if (!found) return [];
      return [
        {
          id: line.id,
          text: found.ahead
            ? m.battery_fleet_level_ahead({ name, level: found.level })
            : m.battery_fleet_level({ name, level: found.level }),
        },
      ];
    });
  });

  let reading = $derived(
    at === null
      ? m.battery_fleet_hint()
      : m.battery_fleet_reading({
          time: when.format(at),
          levels: levels.length
            ? listed.format(levels.map((l) => l.text))
            : m.battery_fleet_no_level(),
        }),
  );

  let dots = $derived.by(() => {
    if (at === null) return [];
    const current = at;
    return lines.flatMap((line) => {
      const found = levelAt(line, current);
      return found ? [{ id: line.id, level: found.level, ahead: found.ahead }] : [];
    });
  });
</script>

<p class="reading" class:idle={at === null} aria-hidden="true">
  {#if at === null}{reading}{:else}<span>
      {m.battery_fleet_reading_time({ time: when.format(at) })}
    </span>
    {#each levels as l (l.id)}<span class="who" style={`--line:${paint.get(l.id)}`}>
        <i></i>{l.text}
      </span>{:else}<span>{m.battery_fleet_no_level()}</span>{/each}{/if}
</p>
<div class="chart">
  <div class="axis-y" aria-hidden="true">
    <span>{m.battery_percent({ level: 100 })}</span><span>
      {m.battery_percent({ level: 50 })}
    </span><span>{m.battery_percent({ level: 0 })}</span>
  </div>
  <BatteryFleetPlot width={W} {win} {axis} {scale} {drawn} {paint} {dots} {reading} bind:at />
  <div class="names" aria-hidden="true">
    {#each labelled as line, i (line.id)}<button
        type="button"
        tabindex="-1"
        style={`--line:${paint.get(line.id)};top:${labelY[i]}%`}
        onclick={() => onchoose(line.id)}
      >
        {names.get(line.id)}
      </button>{/each}
  </div>
</div>
{#if breakTexts.length}<div class="lasted" aria-hidden="true">
    {#each breakTexts as b (b.x)}<span style={`left:${(b.x / W) * 100}%`}>{b.text}</span>{/each}
  </div>{/if}
<div class="axis">
  <span>{edge.format(axis.at(0))}</span><span>{edge.format(axis.at(W))}</span>
</div>
<ul class="legend">
  <li><i class="observed-key"></i>{m.battery_legend_observed()}</li>
  <li><i class="forecast-key"></i>{m.battery_legend_forecast()}</li>
</ul>
<p class="muted">{m.battery_fleet_choose()}</p>

<style>
  .reading {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.15rem 0.75rem;
    min-height: 2.6em;
    margin-top: 0.5rem;
    font-size: 0.9rem;
    font-weight: 650;
    font-variant-numeric: tabular-nums;
  }
  .who {
    display: inline-flex;
    align-items: center;
    gap: 0.3rem;
  }
  .who i {
    width: 0.7rem;
    height: 0.7rem;
    border-radius: 50%;
    background: var(--line);
    border: 1px solid var(--shell-outline);
  }
  .reading.idle {
    color: var(--text-secondary);
    font-size: 0.8rem;
    font-weight: 500;
  }
  .chart {
    display: flex;
    gap: 0.5rem;
  }
  .axis-y {
    display: flex;
    flex-direction: column;
    justify-content: space-between;
    height: 200px;
    color: var(--text-secondary);
    font-size: 0.75rem;
  }
  .lasted {
    position: relative;
    height: 1.1rem;
    margin-inline: 2.5rem 6rem;
    color: var(--text-secondary);
    font-size: 0.65rem;
    font-variant-numeric: tabular-nums;
  }
  .lasted span {
    position: absolute;
    top: 0.2rem;
    transform: translateX(-50%);
    white-space: nowrap;
  }
  .names {
    position: relative;
    width: 5.5rem;
    flex: none;
    height: 200px;
  }
  .names button {
    position: absolute;
    left: 0;
    max-width: 100%;
    transform: translateY(-50%);
    padding-inline-start: 0.35rem;
    border-inline-start: 3px solid var(--line);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    color: var(--text-primary);
    font-size: 0.7rem;
    font-weight: 600;
    text-align: start;
  }
  .axis {
    display: flex;
    justify-content: space-between;
    gap: 1rem;
    margin-inline: 2.5rem 6rem;
    color: var(--text-secondary);
    font-size: 0.75rem;
  }
  .legend {
    display: flex;
    flex-wrap: wrap;
    gap: 0.25rem 1rem;
    margin-top: 0.5rem;
    font-size: 0.8rem;
    color: var(--text-secondary);
    list-style: none;
  }
  .legend li {
    display: inline-flex;
    align-items: center;
    gap: 0.35rem;
  }
  .legend i {
    width: 1.3rem;
  }
  .observed-key {
    border-top: 2px solid var(--text-secondary);
  }
  .forecast-key {
    border-top: 2px dashed var(--text-secondary);
  }
  .muted {
    color: var(--text-secondary);
    font-size: 0.8rem;
  }
  /* On a phone the levels above are the key: the names beside the lines would take the width. */
  @media (max-width: 639px) {
    .names {
      display: none;
    }
    .axis,
    .lasted {
      margin-inline-end: 0;
    }
  }
</style>
