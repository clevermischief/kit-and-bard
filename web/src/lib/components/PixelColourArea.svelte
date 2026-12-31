<script lang="ts">
  // The colour picker's saturation/brightness square ("plane") or its hue strip ("hue"): drag or
  // tap to choose, or focus it and use the arrow keys (Shift for bigger steps).
  import { m } from "../paraglide/messages.js";
  import { drawHue, drawPlane, pointerAt, stepHsv, type Hsv } from "../pixel-colour";

  let {
    axis,
    colour,
    onchange,
  }: { axis: "plane" | "hue"; colour: Hsv; onchange: (next: Hsv) => void } = $props();
  let canvas = $state<HTMLCanvasElement>();
  let dragging = false;
  const pct = (n: number) => Math.round(n * 100);

  $effect(() => {
    const ctx = canvas?.getContext("2d");
    if (!ctx) return;
    if (axis === "hue") drawHue(ctx);
    else drawPlane(ctx, colour.h);
  });

  function choose(event: PointerEvent) {
    const [x, y] = pointerAt(event, (event.currentTarget as HTMLElement).getBoundingClientRect());
    onchange(
      axis === "hue"
        ? { ...colour, h: Math.min(359, Math.round(x * 360)) }
        : { ...colour, s: x, v: 1 - y },
    );
  }

  function down(event: PointerEvent) {
    if (event.button !== 0) return;
    dragging = true;
    (event.currentTarget as HTMLElement).setPointerCapture(event.pointerId);
    (event.currentTarget as HTMLElement).focus();
    choose(event);
  }

  function key(event: KeyboardEvent) {
    const next = stepHsv(colour, event.key, event.shiftKey, axis);
    if (!next) return;
    event.preventDefault();
    onchange(next);
  }

  const thumb = $derived(
    axis === "hue"
      ? `left:${(colour.h / 360) * 100}%`
      : `left:${colour.s * 100}%;top:${(1 - colour.v) * 100}%`,
  );
</script>

<!-- role="slider" with a value text naming both axes, as a two-way slider has no ARIA role of its own. -->
<div
  class="area {axis}"
  role="slider"
  tabindex="0"
  aria-label={axis === "hue" ? m.pixel_picker_hue() : m.pixel_picker_plane()}
  aria-valuemin={0}
  aria-valuemax={axis === "hue" ? 359 : 100}
  aria-valuenow={axis === "hue" ? Math.round(colour.h) : pct(colour.s)}
  aria-valuetext={axis === "hue"
    ? m.pixel_picker_hue_value({ h: Math.round(colour.h) })
    : m.pixel_picker_plane_value({ s: pct(colour.s), v: pct(colour.v) })}
  onpointerdown={down}
  onpointermove={(e) => {
    if (dragging) choose(e);
  }}
  onpointerup={() => (dragging = false)}
  onpointercancel={() => (dragging = false)}
  onkeydown={key}
>
  <canvas
    bind:this={canvas}
    width={axis === "hue" ? 360 : 128}
    height={axis === "hue" ? 1 : 128}
    aria-hidden="true"
  ></canvas>
  <span class="thumb" style={thumb} aria-hidden="true"></span>
</div>

<style>
  .area {
    position: relative;
    touch-action: none;
    border-radius: var(--radius-sm);
    cursor: crosshair;
  }
  .area:focus-visible {
    outline: 3px solid var(--focus-ring);
    outline-offset: 2px;
  }
  .plane {
    aspect-ratio: 1;
    width: 100%;
    max-width: 16rem;
  }
  .hue {
    height: 1.75rem;
    width: 100%;
    max-width: 16rem;
  }
  canvas {
    display: block;
    width: 100%;
    height: 100%;
    border-radius: inherit;
  }
  /* Two rings, light inside dark, so the thumb shows on every colour. */
  .thumb {
    position: absolute;
    width: 1.1rem;
    height: 1.1rem;
    border: 2px solid var(--pixel-thumb-light);
    border-radius: 50%;
    box-shadow:
      0 0 0 1px var(--pixel-thumb-dark),
      inset 0 0 0 1px var(--pixel-thumb-dark);
    transform: translate(-50%, -50%);
    pointer-events: none;
  }
  .hue .thumb {
    top: 50%;
    height: 2.1rem;
    border-radius: var(--radius-sm);
    width: 0.75rem;
  }
</style>
