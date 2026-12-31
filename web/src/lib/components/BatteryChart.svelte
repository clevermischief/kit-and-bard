<script lang="ts">
  // The battery chart: a smooth line through each level change, a dotted line across the
  // gaps that steps to the next reading, a band while charging. A cursor, a finger or the arrow
  // keys read the level and the approximate time of each step. Past now, a dashed forecast in its
  // likely range, with ticks where it crosses 25, 50 and 75%. Time is condensed: each
  // stretch of readings keeps its scale, each gap becomes the same narrow break.
  import type { BatteryReport, Forecast } from "../api/types.gen";
  import { breakLabels, condensedAxis } from "../battery-axis";
  import { chartEnd, levelAhead } from "../battery-forecast";
  import { stepAt, steps, stretches, type Scale, type Step } from "../battery-curve";
  import { m } from "../paraglide/messages.js";
  import { getLocale } from "../paraglide/runtime.js";
  import BatteryChartPlot from "./BatteryChartPlot.svelte";

  let {
    report,
    compact = false,
    forecast = null,
    label = m.battery_chart_label(),
  }: {
    report: BatteryReport;
    compact?: boolean;
    forecast?: Forecast | null;
    label?: string;
  } = $props();
  const W = 1000;
  const when = new Intl.DateTimeFormat(getLocale(), {
    weekday: "short",
    hour: "numeric",
    minute: "2-digit",
  });
  const edge = new Intl.DateTimeFormat(getLocale(), { dateStyle: "short", timeStyle: "short" });

  let all = $derived(stretches(report));
  let list = $derived(steps(all));
  let end = $derived(chartEnd(report.to, forecast));
  let axis = $derived(
    condensedAxis(
      [
        ...all.map((s) => ({ from: s.first.at, to: s.last.at })),
        ...(forecast ? [{ from: forecast.from, to: end }] : []),
      ],
      W,
    ),
  );
  let scale = $derived<Scale>({ x: axis.x, y: (level) => 4 + (100 - level) * 0.92 });
  let breakTexts = $derived(breakLabels(axis.breaks, getLocale()));
  let active = $state<number | null>(null);
  let ahead = $state<number | null>(null);
  $effect(() => {
    void report;
    void forecast;
    active = null;
    ahead = null;
  });
  let step = $derived<Step | null>(active === null ? null : (list[active] ?? null));
  let pin = $derived(
    step === null
      ? null
      : step.kind === "gap"
        ? (scale.x(step.from) + scale.x(step.to)) / 2
        : scale.x(step.at),
  );

  function describe(s: Step): string {
    return s.kind === "gap"
      ? m.battery_step_gap({
          from: when.format(s.from),
          to: when.format(s.to),
          before: String(s.before),
          after: String(s.after),
        })
      : m.battery_step_level({ level: String(s.level), time: when.format(s.at) });
  }
  function forecastReading(f: Forecast, at: number): string {
    const level = (path: Forecast["mid"]) => Math.round(levelAhead(path, at));
    const a = level(f.fast),
      b = level(f.slow);
    return m.battery_forecast_reading({
      level: level(f.mid),
      low: Math.min(a, b),
      high: Math.max(a, b),
      time: when.format(at),
    });
  }
  let text = $derived(
    ahead !== null && forecast
      ? forecastReading(forecast, ahead)
      : step
        ? describe(step)
        : m.battery_chart_hint(),
  );

  let box: HTMLDivElement | undefined = $state();
  function pick(event: PointerEvent) {
    if (!box || list.length === 0) return;
    const rect = box.getBoundingClientRect();
    const fraction = Math.min(
      1,
      Math.max(0, (event.clientX - rect.left) / Math.max(1, rect.width)),
    );
    const at = axis.at(fraction * W);
    if (forecast && at > forecast.from) {
      ahead = at;
      active = null;
      return;
    }
    ahead = null;
    const index = stepAt(list, at);
    if (index >= 0) active = index;
  }
  function down(event: PointerEvent) {
    box?.setPointerCapture(event.pointerId);
    pick(event);
  }
  function key(event: KeyboardEvent) {
    if (list.length === 0) return;
    const last = list.length - 1,
      at = active ?? last;
    const next =
      event.key === "ArrowLeft"
        ? Math.max(0, at - 1)
        : event.key === "ArrowRight"
          ? Math.min(last, at + 1)
          : event.key === "Home"
            ? 0
            : event.key === "End"
              ? last
              : null;
    if (next === null) return;
    event.preventDefault();
    ahead = null;
    active = next;
  }
</script>

{#if all.length === 0}<p class="muted">{m.battery_empty()}</p>
{:else}
  <p class="reading" class:idle={!step && ahead === null} aria-hidden="true">{text}</p>
  <div class="chart" class:compact>
    <div class="levels" aria-hidden="true">
      <span>{m.battery_percent({ level: 100 })}</span><span>
        {m.battery_percent({ level: 50 })}
      </span><span>{m.battery_percent({ level: 0 })}</span>
    </div>
    <div
      class="plot"
      bind:this={box}
      role="slider"
      tabindex="0"
      aria-label={label}
      aria-valuemin={0}
      aria-valuemax={Math.max(0, list.length - 1)}
      aria-valuenow={active ?? list.length - 1}
      aria-valuetext={text}
      onpointerdown={down}
      onpointermove={(event) => {
        if (event.pointerType === "mouse" || event.buttons) pick(event);
      }}
      onkeydown={key}
    >
      <BatteryChartPlot
        width={W}
        stretches={all}
        breaks={axis.breaks}
        {scale}
        {forecast}
        {step}
        {pin}
        {ahead}
      />
    </div>
  </div>
  {#if breakTexts.length}<div class="lasted" aria-hidden="true">
      {#each breakTexts as b (b.x)}<span style={`left:${(b.x / W) * 100}%`}>{b.text}</span>{/each}
    </div>{/if}
  <div class="axis">
    <span>{edge.format(axis.at(0))}</span><span>{edge.format(axis.at(W))}</span>
  </div>
  {#if forecast}
    <ul class="legend" aria-label={label}>
      <li><i class="observed-key"></i>{m.battery_legend_observed()}</li>
      <li><i class="forecast-key"></i>{m.battery_legend_forecast()}</li>
      <li><i class="range-key"></i>{m.battery_legend_range()}</li>
    </ul>
  {/if}
{/if}

<style>
  .chart {
    display: flex;
    gap: 0.5rem;
    margin-top: 0.25rem;
  }
  .levels {
    display: flex;
    flex-direction: column;
    justify-content: space-between;
    height: 180px;
    color: var(--text-secondary);
    font-size: 0.75rem;
  }
  .plot {
    position: relative;
    flex: 1;
    min-width: 0;
    height: 180px;
    touch-action: pan-y;
    cursor: crosshair;
    border-radius: var(--radius-sm);
  }
  .plot:focus-visible {
    outline: 2px solid var(--accent-kit);
    outline-offset: 2px;
  }
  .compact .levels,
  .compact .plot {
    height: 120px;
  }
  .lasted {
    position: relative;
    height: 1.1rem;
    margin-inline-start: 2.5rem;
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
    border-top: 2px solid var(--accent-kit);
  }
  .forecast-key {
    border-top: 2px dashed var(--accent-kit);
  }
  .range-key {
    height: 0.65rem;
    background: color-mix(in srgb, var(--accent-kit) 14%, transparent);
  }
  .reading {
    min-height: 1.4em;
    margin-top: 0.5rem;
    font-size: 0.9rem;
    font-weight: 650;
    font-variant-numeric: tabular-nums;
  }
  .reading.idle {
    color: var(--text-secondary);
    font-size: 0.8rem;
    font-weight: 500;
  }
  .axis {
    display: flex;
    justify-content: space-between;
    gap: 1rem;
    margin-inline-start: 2.5rem;
    color: var(--text-secondary);
    font-size: 0.75rem;
  }
  .muted {
    color: var(--text-secondary);
    font-size: 0.8rem;
    min-height: 1em;
  }
</style>
