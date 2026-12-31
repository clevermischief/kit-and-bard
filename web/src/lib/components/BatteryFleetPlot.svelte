<script lang="ts">
  import type { Axis } from "../battery-axis";
  import type { Scale } from "../battery-curve";
  import type { FleetWindow } from "../battery-fleet";
  import { m } from "../paraglide/messages.js";

  let {
    width,
    win,
    axis,
    scale,
    drawn,
    paint,
    dots,
    reading,
    at = $bindable(),
  }: {
    width: number;
    win: FleetWindow;
    axis: Axis;
    scale: Scale;
    drawn: readonly { id: string; paths: string[]; ahead: string }[];
    paint: ReadonlyMap<string, string>;
    dots: readonly { id: string; level: number; ahead: boolean }[];
    reading: string;
    at: number | null;
  } = $props();

  let box: HTMLDivElement | undefined = $state();

  function pick(event: PointerEvent) {
    if (!box) return;
    const rect = box.getBoundingClientRect();
    at = axis.at(
      Math.min(1, Math.max(0, (event.clientX - rect.left) / Math.max(1, rect.width))) * width,
    );
  }

  function key(event: KeyboardEvent) {
    // Steps across the chart as drawn, so a break takes one step, not hours of them.
    const x = scale.x(at ?? win.now);
    const step = width / 48;
    const next =
      event.key === "ArrowLeft"
        ? x - step
        : event.key === "ArrowRight"
          ? x + step
          : event.key === "Home"
            ? 0
            : event.key === "End"
              ? width
              : null;
    if (next === null) return;
    event.preventDefault();
    at = axis.at(Math.min(width, Math.max(0, next)));
  }
</script>

<div
  class="plot"
  bind:this={box}
  role="slider"
  tabindex="0"
  aria-label={m.battery_fleet_label()}
  aria-valuemin={win.from}
  aria-valuemax={win.to}
  aria-valuenow={at ?? win.now}
  aria-valuetext={reading}
  onpointerdown={(event) => {
    box?.setPointerCapture(event.pointerId);
    pick(event);
  }}
  onpointermove={(event) => {
    if (event.pointerType === "mouse" || event.buttons) pick(event);
  }}
  onpointerleave={(event) => {
    if (event.pointerType === "mouse") at = null;
  }}
  onkeydown={key}
>
  <svg viewBox={`0 0 ${width} 100`} preserveAspectRatio="none" aria-hidden="true">
    {#each [4, 50, 96] as y (y)}<line class="grid" x1="0" x2={width} y1={y} y2={y} />{/each}
    <line class="now" x1={scale.x(win.now)} x2={scale.x(win.now)} y1="0" y2="100" />
    {#each drawn as line (line.id)}
      <g style={`--line:${paint.get(line.id)}`}>
        {#each line.paths as d, i (i)}<path class="edge" {d} /><path class="line" {d} />{/each}
        {#if line.ahead}<path class="edge ahead-edge" d={line.ahead} /><path
            class="ahead"
            d={line.ahead}
          />{/if}
      </g>
    {/each}
    {#if at !== null}<line class="cursor" x1={scale.x(at)} x2={scale.x(at)} y1="0" y2="100" />{/if}
  </svg>
  {#each axis.breaks as b (b.from)}<span class="break" style={`left:${(b.x / width) * 100}%`}
    ></span>{/each}
  {#each dots as dot (dot.id)}<span
      class="dot"
      class:hollow={dot.ahead}
      style={`--line:${paint.get(dot.id)};left:${(scale.x(at ?? 0) / width) * 100}%;top:${scale.y(dot.level)}%`}
    ></span>{/each}
  <span class="now-label" style={`left:${(scale.x(win.now) / width) * 100}%`}>
    {m.battery_fleet_now_short()}
  </span>
</div>

<style>
  .plot {
    position: relative;
    flex: 1;
    min-width: 0;
    height: 200px;
    touch-action: pan-y;
    cursor: crosshair;
    border-radius: var(--radius-sm);
  }
  .plot:focus-visible {
    outline: 2px solid var(--accent-kit);
    outline-offset: 2px;
  }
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
  .now {
    stroke: var(--text-secondary);
    stroke-width: 1;
    stroke-dasharray: 1 3;
    vector-effect: non-scaling-stroke;
  }
  /* A darker edge under each line keeps pale shells (white, yellow) visible in a light theme. */
  .edge {
    fill: none;
    stroke: var(--shell-outline);
    stroke-width: 4.5;
    stroke-linecap: round;
    stroke-linejoin: round;
    vector-effect: non-scaling-stroke;
  }
  .ahead-edge {
    stroke-dasharray: 6 5;
    stroke-linecap: butt;
  }
  .line {
    fill: none;
    stroke: var(--line);
    stroke-width: 2.5;
    stroke-linecap: round;
    stroke-linejoin: round;
    vector-effect: non-scaling-stroke;
  }
  .ahead {
    fill: none;
    stroke: var(--line);
    stroke-width: 2;
    stroke-dasharray: 6 5;
    vector-effect: non-scaling-stroke;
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
    background: var(--line);
    border: 2px solid var(--bg-surface);
    pointer-events: none;
  }
  .dot.hollow {
    background: var(--bg-surface);
    border-color: var(--line);
  }
  .now-label {
    position: absolute;
    top: -1.1rem;
    transform: translateX(-50%);
    color: var(--text-secondary);
    font-size: 0.65rem;
    pointer-events: none;
  }
  /* A break: a pale strip where time with no player's line was taken out, "//" at the foot. */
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
</style>
