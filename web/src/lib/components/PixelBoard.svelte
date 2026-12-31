<script lang="ts">
  // Pixel Lab's drawing board: the icon enlarged, with transparency shown as checks and
  // an optional grid. A finger, pen or mouse draws; keyboard users move a cursor with the
  // arrow keys and draw with Space or Enter. The page stops scrolling while a stroke is drawn.
  // A picture to trace can lie under the drawing, placed as its fit shrinks it.
  import { m } from "../paraglide/messages.js";
  import type { PixelEditor } from "../pixel-editor";
  import type { Trace } from "../pixel-trace";
  import type { Cell } from "../pixel-tools";

  let {
    editor,
    version,
    grid,
    trace,
  }: { editor: PixelEditor; version: number; grid: boolean; trace?: Trace | undefined } = $props();
  let canvas = $state<HTMLCanvasElement>(),
    under = $state<HTMLCanvasElement>();
  let cursor = $state<Cell>([0, 0]),
    showCursor = $state(false),
    pointer = -1;
  const side = $derived(editor.doc.side);
  const id = $props.id();

  $effect(() => {
    void version;
    const ctx = canvas?.getContext("2d");
    ctx?.putImageData(new ImageData(new Uint8ClampedArray(editor.pixels()), side, side), 0, 0);
  });

  $effect(() => {
    const ctx = under?.getContext("2d");
    if (!ctx || !under || !trace) return;
    const k = under.width / side,
      a = trace.area;
    ctx.clearRect(0, 0, under.width, under.height);
    ctx.imageSmoothingQuality = "high";
    ctx.drawImage(trace.image, a.sx, a.sy, a.sw, a.sh, a.ox * k, a.oy * k, a.dw * k, a.dh * k);
  });

  function cellAt(event: PointerEvent): Cell | undefined {
    if (!canvas) return undefined;
    const r = canvas.getBoundingClientRect();
    const x = Math.floor(((event.clientX - r.left) / r.width) * side),
      y = Math.floor(((event.clientY - r.top) / r.height) * side);
    return x >= 0 && y >= 0 && x < side && y < side ? [x, y] : undefined;
  }

  function down(event: PointerEvent) {
    if (pointer !== -1 || (event.pointerType === "mouse" && event.button !== 0)) return;
    const cell = cellAt(event);
    if (!cell) return;
    event.preventDefault();
    pointer = event.pointerId;
    canvas?.setPointerCapture(event.pointerId);
    showCursor = false;
    editor.press(cell);
    if (editor.tool === "eyedropper" || editor.tool === "fill") pointer = -1;
  }

  function move(event: PointerEvent) {
    if (event.pointerId !== pointer) return;
    const cell = cellAt(event);
    if (cell) editor.drag(cell);
  }

  function up(event: PointerEvent) {
    if (event.pointerId !== pointer) return;
    pointer = -1;
    editor.release();
  }

  const STEPS: Record<string, Cell> = {
    ArrowLeft: [-1, 0],
    ArrowRight: [1, 0],
    ArrowUp: [0, -1],
    ArrowDown: [0, 1],
  };
  function key(event: KeyboardEvent) {
    const step = STEPS[event.key];
    if (step) {
      event.preventDefault();
      showCursor = true;
      const next: Cell = [
        Math.min(side - 1, Math.max(0, cursor[0] + step[0])),
        Math.min(side - 1, Math.max(0, cursor[1] + step[1])),
      ];
      cursor = next;
      return;
    }
    if (event.key === " " || event.key === "Enter") {
      event.preventDefault();
      showCursor = true;
      editor.press(cursor);
      if (editor.tool !== "eyedropper") editor.release();
    }
  }
</script>

<div class="board" class:grid style={`--side:${side}`}>
  {#if trace?.shown}<canvas
      bind:this={under}
      class="under"
      width={512}
      height={512}
      aria-hidden="true"
      style={`opacity:${trace.opacity}`}
    ></canvas>{/if}
  <canvas
    bind:this={canvas}
    width={side}
    height={side}
    tabindex="0"
    aria-label={m.pixel_board_label({ size: side })}
    aria-describedby={id + "-help"}
    onkeydown={key}
    onfocus={() => (showCursor = true)}
    onblur={() => (showCursor = false)}
    onpointerdown={down}
    onpointermove={move}
    onpointerup={up}
    onpointercancel={up}
    onlostpointercapture={up}
  ></canvas>
  {#if showCursor}<span
      class="cursor"
      aria-hidden="true"
      style={`--x:${cursor[0]};--y:${cursor[1]}`}
    ></span>{/if}
</div>
<p id={id + "-help"} class="sr-only">{m.pixel_board_help()}</p>
<p class="sr-only" aria-live="polite">
  {showCursor ? m.pixel_board_cursor({ x: cursor[0] + 1, y: cursor[1] + 1 }) : ""}
</p>

<style>
  .board {
    position: relative;
    width: min(100%, 28rem);
    aspect-ratio: 1;
    margin-inline: auto;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-sm);
    background: repeating-conic-gradient(var(--pixel-check-a) 0 25%, var(--pixel-check-b) 0 50%) 0
      0 / calc(200% / var(--side)) calc(200% / var(--side));
    touch-action: none;
    user-select: none;
    -webkit-user-select: none;
  }
  .board:has(canvas:focus-visible) {
    outline: 3px solid var(--focus-ring);
    outline-offset: 2px;
  }
  canvas:focus {
    outline: none;
  }
  canvas {
    position: relative;
    display: block;
    width: 100%;
    height: 100%;
    image-rendering: pixelated;
    cursor: crosshair;
    touch-action: none;
  }
  .under {
    position: absolute;
    inset: 0;
    image-rendering: auto;
    pointer-events: none;
  }
  .grid::after {
    content: "";
    position: absolute;
    inset: 0;
    pointer-events: none;
    background-image:
      linear-gradient(to right, var(--pixel-grid) 1px, transparent 1px),
      linear-gradient(to bottom, var(--pixel-grid) 1px, transparent 1px);
    background-size: calc(100% / var(--side)) calc(100% / var(--side));
  }
  .cursor {
    position: absolute;
    left: calc(var(--x) * 100% / var(--side));
    top: calc(var(--y) * 100% / var(--side));
    width: calc(100% / var(--side));
    height: calc(100% / var(--side));
    box-shadow: inset 0 0 0 2px var(--pixel-cursor);
    pointer-events: none;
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
