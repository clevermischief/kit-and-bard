<script lang="ts">
  import type { Forecast } from "../api/types.gen";
  import type { Break } from "../battery-axis";
  import {
    chargingSpans,
    curvePath,
    gapPath,
    pairs,
    type Scale,
    type Step,
    type Stretch,
  } from "../battery-curve";
  import { bandPath, levelAhead, linePath } from "../battery-forecast";
  import { m } from "../paraglide/messages.js";

  let {
    width,
    stretches,
    breaks,
    scale,
    forecast,
    step,
    pin,
    ahead,
  }: {
    width: number;
    stretches: Stretch[];
    breaks: Break[];
    scale: Scale;
    forecast: Forecast | null;
    step: Step | null;
    pin: number | null;
    ahead: number | null;
  } = $props();

  let lines = $derived(stretches.map((s) => curvePath(s.knots, scale)));
  let gaps = $derived(pairs(stretches).map(([before, after]) => gapPath(before, after, scale)));
  let bands = $derived(
    stretches.flatMap(chargingSpans).map((span) => ({
      x: scale.x(span.from),
      w: Math.max(1, scale.x(span.to) - scale.x(span.from)),
    })),
  );
  let aheadLine = $derived(forecast ? linePath(forecast.mid, scale) : "");
  let aheadBand = $derived(forecast ? bandPath(forecast.fast, forecast.slow, scale) : "");
</script>

<svg viewBox={`0 0 ${width} 100`} preserveAspectRatio="none" aria-hidden="true">
  {#each [4, 50, 96] as y (y)}<line class="grid" x1="0" x2={width} y1={y} y2={y} />{/each}
  {#each bands as band, i (i)}<rect
      class="charging"
      x={band.x}
      y="0"
      width={band.w}
      height="100"
    />{/each}
  {#if step?.kind === "gap"}<rect
      class="hole"
      x={scale.x(step.from)}
      y="0"
      width={Math.max(1, scale.x(step.to) - scale.x(step.from))}
      height="100"
    />{/if}
  {#each gaps as d, i (i)}<path class="gap" {d} />{/each}
  {#each lines as d, i (i)}<path class="line" {d} />{/each}
  {#if forecast}
    <path class="ahead-band" d={aheadBand} />
    <line class="now" x1={scale.x(forecast.from)} x2={scale.x(forecast.from)} y1="0" y2="100" />
    <path class="ahead" d={aheadLine} />
  {/if}
  {#if ahead !== null}<line
      class="cursor"
      x1={scale.x(ahead)}
      x2={scale.x(ahead)}
      y1="0"
      y2="100"
    />{/if}
  {#if pin !== null && step?.kind === "level"}<line
      class="cursor"
      x1={pin}
      x2={pin}
      y1="0"
      y2="100"
    />{/if}
</svg>
{#each breaks as b (b.from)}<span class="break" style={`left:${(b.x / width) * 100}%`}
  ></span>{/each}
{#each forecast?.ticks ?? [] as t (t.level)}<span
    class="tick"
    style={`left:${(scale.x(t.at) / width) * 100}%;top:${scale.y(t.level)}%`}
  >
    {m.battery_percent({ level: t.level })}
  </span>{/each}
{#if ahead !== null && forecast}<span
    class="dot ahead-dot"
    style={`left:${(scale.x(ahead) / width) * 100}%;top:${scale.y(levelAhead(forecast.mid, ahead))}%`}
  ></span>{/if}
{#if pin !== null && step?.kind === "level"}<span
    class="dot"
    style={`left:${(pin / width) * 100}%;top:${scale.y(step.level)}%`}
  ></span>{/if}

<style>
  svg {
    display: block;
    width: 100%;
    height: 100%;
    overflow: visible;
  }
  .grid {
    stroke: var(--border-subtle);
    stroke-width: 1;
    vector-effect: non-scaling-stroke;
  }
  .charging {
    fill: color-mix(in srgb, var(--status-ok) 16%, transparent);
  }
  .hole {
    fill: color-mix(in srgb, var(--text-secondary) 10%, transparent);
  }
  .line {
    fill: none;
    stroke: var(--accent-kit);
    stroke-width: 2.5;
    stroke-linecap: round;
    stroke-linejoin: round;
    vector-effect: non-scaling-stroke;
  }
  .gap {
    fill: none;
    stroke: var(--text-secondary);
    stroke-width: 1.5;
    stroke-dasharray: 2 4;
    vector-effect: non-scaling-stroke;
  }
  /* A break: a pale strip where time with no readings was taken out, with a short "//" at the foot. */
  .break {
    position: absolute;
    top: 0;
    bottom: 0;
    width: 0.5rem;
    margin-left: -0.25rem;
    pointer-events: none;
    background: color-mix(in srgb, var(--text-secondary) 9%, transparent);
  }
  .break::before,
  .break::after {
    content: "";
    position: absolute;
    bottom: -0.3rem;
    width: 1px;
    height: 0.8rem;
    background: var(--text-secondary);
    transform: rotate(20deg);
  }
  .break::before {
    left: 0.1rem;
  }
  .break::after {
    right: 0.1rem;
  }
  .ahead {
    fill: none;
    stroke: var(--accent-kit);
    stroke-width: 2;
    stroke-dasharray: 6 5;
    vector-effect: non-scaling-stroke;
  }
  .ahead-band {
    fill: color-mix(in srgb, var(--accent-kit) 14%, transparent);
    stroke: none;
  }
  .now {
    stroke: var(--text-secondary);
    stroke-width: 1;
    stroke-dasharray: 1 3;
    vector-effect: non-scaling-stroke;
  }
  .tick {
    position: absolute;
    transform: translate(-50%, -140%);
    padding: 0 0.2rem;
    border-radius: var(--radius-sm);
    background: var(--bg-surface);
    color: var(--text-secondary);
    font-size: 0.65rem;
    font-weight: 600;
    pointer-events: none;
    white-space: nowrap;
  }
  .tick::after {
    content: "";
    position: absolute;
    left: 50%;
    top: 100%;
    width: 1px;
    height: 0.35rem;
    background: var(--text-secondary);
  }
  .ahead-dot {
    background: var(--bg-surface);
    border-color: var(--accent-kit);
  }
  .cursor {
    stroke: var(--text-secondary);
    stroke-width: 1;
    vector-effect: non-scaling-stroke;
  }
  .dot {
    position: absolute;
    width: 0.7rem;
    height: 0.7rem;
    margin: -0.35rem 0 0 -0.35rem;
    border-radius: 50%;
    background: var(--accent-kit);
    border: 2px solid var(--bg-surface);
    pointer-events: none;
  }
</style>
