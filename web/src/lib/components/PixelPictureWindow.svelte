<script lang="ts">
  // The square window on a picture: drag it to move it, drag its corner to resize it, or
  // use the arrow keys (Shift for bigger steps) and + and −. The size slider does the same.
  import { m } from "../paraglide/messages.js";
  import { nudgeSquare, type SourcePicture } from "../pixel-picture";
  import type { Square } from "../pixel-resample";

  let { src, square = $bindable() }: { src: SourcePicture; square: Square } = $props();
  let shown = $state<HTMLCanvasElement>(),
    frame = $state<HTMLDivElement>();
  let drag: { id: number; resize: boolean; x: number; y: number; from: Square } | undefined;
  const id = $props.id();
  const w = $derived(src.picture.width),
    h = $derived(src.picture.height);
  const least = $derived(Math.min(16, w, h)),
    most = $derived(Math.min(w, h));

  $effect(() => {
    if (!shown) return;
    const k = Math.min(1, 640 / Math.max(w, h));
    shown.width = Math.round(w * k);
    shown.height = Math.round(h * k);
    shown.getContext("2d")?.drawImage(src.image, 0, 0, shown.width, shown.height);
  });

  function down(event: PointerEvent, resize: boolean) {
    if (drag || (event.pointerType === "mouse" && event.button !== 0)) return;
    event.preventDefault();
    event.stopPropagation();
    (event.currentTarget as HTMLElement).setPointerCapture(event.pointerId);
    drag = { id: event.pointerId, resize, x: event.clientX, y: event.clientY, from: square };
  }

  function move(event: PointerEvent) {
    if (!drag || event.pointerId !== drag.id || !frame) return;
    const k = w / frame.getBoundingClientRect().width;
    const dx = (event.clientX - drag.x) * k,
      dy = (event.clientY - drag.y) * k;
    const f = drag.from;
    square = drag.resize
      ? nudgeSquare(src.picture, { ...f, size: Math.max(dx, dy) + f.size }, 0, 0)
      : nudgeSquare(src.picture, f, dx, dy);
    if (drag.resize)
      square = { ...square, x: Math.min(f.x, w - square.size), y: Math.min(f.y, h - square.size) };
  }

  function up(event: PointerEvent) {
    if (drag?.id === event.pointerId) drag = undefined;
  }

  function key(event: KeyboardEvent) {
    const step = event.shiftKey ? Math.max(1, Math.round(most / 10)) : 1;
    const moves: Record<string, [number, number, number]> = {
      ArrowLeft: [-step, 0, 0],
      ArrowRight: [step, 0, 0],
      ArrowUp: [0, -step, 0],
      ArrowDown: [0, step, 0],
      "+": [0, 0, 2 * step],
      "=": [0, 0, 2 * step],
      "-": [0, 0, -2 * step],
    };
    const by = moves[event.key];
    if (!by) return;
    event.preventDefault();
    square = nudgeSquare(src.picture, square, ...by);
  }

  function resized(event: Event) {
    const size = Number((event.currentTarget as HTMLInputElement).value);
    square = nudgeSquare(src.picture, square, 0, 0, size - square.size);
  }
</script>

<div class="window">
  <div
    class="frame"
    bind:this={frame}
    style={`aspect-ratio:${w} / ${h}; max-width:calc(18rem * ${w} / ${h})`}
  >
    <canvas bind:this={shown} aria-hidden="true"></canvas>
    <!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions (keyboard help is aria-describedby, as on the board) -->
    <div
      class="square"
      role="group"
      tabindex="0"
      aria-label={m.pixel_window_label()}
      aria-describedby={id + "-help"}
      style={`left:${(square.x / w) * 100}%; top:${(square.y / h) * 100}%; width:${(square.size / w) * 100}%; height:${(square.size / h) * 100}%`}
      onkeydown={key}
      onpointerdown={(e) => down(e, false)}
      onpointermove={move}
      onpointerup={up}
      onpointercancel={up}
    >
      <span
        class="corner"
        aria-hidden="true"
        onpointerdown={(e) => down(e, true)}
        onpointermove={move}
        onpointerup={up}
        onpointercancel={up}
      ></span>
    </div>
  </div>
  <p id={id + "-help"} class="help">{m.pixel_window_help()}</p>
  <label class="size">
    {m.pixel_window_size()}
    <input type="range" min={least} max={most} value={square.size} oninput={resized} />
  </label>
  <p class="sr-only" aria-live="polite">
    {m.pixel_window_where({ size: square.size, x: square.x, y: square.y })}
  </p>
</div>

<style>
  .window {
    display: grid;
    gap: 0.5rem;
    justify-items: center;
  }
  .frame {
    position: relative;
    width: 100%;
    overflow: hidden;
    border-radius: var(--radius-sm);
    background: repeating-conic-gradient(var(--pixel-check-a) 0 25%, var(--pixel-check-b) 0 50%) 0
      0 / 1rem 1rem;
    touch-action: none;
    user-select: none;
  }
  canvas {
    display: block;
    width: 100%;
    height: 100%;
  }
  .square {
    position: absolute;
    box-shadow:
      inset 0 0 0 2px var(--pixel-thumb-dark),
      inset 0 0 0 4px var(--pixel-thumb-light),
      0 0 0 100vmax var(--pixel-window-shade);
    cursor: move;
    touch-action: none;
  }
  .square:focus-visible {
    outline: 3px solid var(--focus-ring);
    outline-offset: 5px;
  }
  .corner {
    position: absolute;
    right: 0;
    bottom: 0;
    width: 1.5rem;
    height: 1.5rem;
    border-radius: 999px;
    background: var(--pixel-thumb-light);
    box-shadow: 0 0 0 2px var(--pixel-thumb-dark);
    cursor: nwse-resize;
    touch-action: none;
  }
  .help {
    color: var(--text-secondary);
    font-size: 0.85rem;
    text-align: center;
  }
  .size {
    display: grid;
    gap: 0.25rem;
    width: min(100%, 18rem);
    font-size: 0.9rem;
  }
  .size input {
    width: 100%;
    min-height: var(--hit-target);
    accent-color: var(--accent-kit);
  }
  .sr-only {
    position: absolute;
    width: 1px;
    height: 1px;
    overflow: hidden;
    clip-path: inset(50%);
    white-space: nowrap;
  }
</style>
