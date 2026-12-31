<script lang="ts">
  import { m } from "../paraglide/messages.js";
  import type { Picture } from "../pixel-resample";
  import { applyMask, brushMask, removeConnected, type Point } from "../pixel-processing/mask";

  let {
    picture,
    mask,
    tool,
    tolerance,
    radius,
    view,
    onbegin,
    onchange,
  }: {
    picture: Picture;
    mask: Uint8Array;
    tool: "select" | "erase" | "restore";
    tolerance: number;
    radius: number;
    view: "cutout" | "original" | "mask";
    onbegin: () => void;
    onchange: (mask: Uint8Array) => void;
  } = $props();
  let canvas = $state<HTMLCanvasElement>(),
    cursor = $state<Point>({ x: 0, y: 0 });
  const id = $props.id();
  let last: Point | undefined;

  $effect(() => {
    const source = view === "original" ? picture : applyMask(picture, mask);
    const data = new Uint8ClampedArray(source.data);
    if (view === "mask")
      mask.forEach((_, p) => {
        const a = source.data[p * 4 + 3] ?? 0;
        data.set([a, a, a, 255], p * 4);
      });
    canvas
      ?.getContext("2d")
      ?.putImageData(new ImageData(data, picture.width, picture.height), 0, 0);
  });

  function at(event: PointerEvent): Point {
    const box = (event.currentTarget as HTMLCanvasElement).getBoundingClientRect();
    return {
      x: Math.max(
        0,
        Math.min(
          picture.width - 1,
          Math.floor(((event.clientX - box.left) / box.width) * picture.width),
        ),
      ),
      y: Math.max(
        0,
        Math.min(
          picture.height - 1,
          Math.floor(((event.clientY - box.top) / box.height) * picture.height),
        ),
      ),
    };
  }

  function change(point: Point, from = point) {
    cursor = point;
    onchange(
      tool === "select"
        ? removeConnected(picture, mask, point, tolerance)
        : brushMask(picture, mask, { from, to: point, radius, restore: tool === "restore" }),
    );
  }

  function down(event: PointerEvent) {
    if (event.button !== 0) return;
    event.preventDefault();
    const target = event.currentTarget as HTMLCanvasElement;
    target.focus();
    target.setPointerCapture(event.pointerId);
    onbegin();
    change(at(event));
    last = tool === "select" ? undefined : cursor;
  }

  function move(event: PointerEvent) {
    if (!last) return;
    const next = at(event);
    change(next, last);
    last = next;
  }

  function key(event: KeyboardEvent) {
    const delta: Record<string, Point> = {
      ArrowLeft: { x: -1, y: 0 },
      ArrowRight: { x: 1, y: 0 },
      ArrowUp: { x: 0, y: -1 },
      ArrowDown: { x: 0, y: 1 },
    };
    const d = delta[event.key],
      step = event.shiftKey ? 8 : 1;
    if (d) {
      event.preventDefault();
      cursor = {
        x: Math.max(0, Math.min(picture.width - 1, cursor.x + d.x * step)),
        y: Math.max(0, Math.min(picture.height - 1, cursor.y + d.y * step)),
      };
    } else if (event.key === " " || event.key === "Enter") {
      event.preventDefault();
      onbegin();
      change({
        x: Math.min(cursor.x, picture.width - 1),
        y: Math.min(cursor.y, picture.height - 1),
      });
    }
  }
</script>

<div class="source">
  <canvas
    bind:this={canvas}
    width={picture.width}
    height={picture.height}
    tabindex="0"
    role="button"
    aria-label={m.pixel_adjust_canvas()}
    aria-describedby={id + "-help"}
    onpointerdown={down}
    onpointermove={move}
    onpointerup={() => (last = undefined)}
    onpointercancel={() => (last = undefined)}
    onlostpointercapture={() => (last = undefined)}
    onkeydown={key}
  ></canvas>
  <p id={id + "-help"}>{m.pixel_adjust_canvas_help()}</p>
  <p aria-live="polite">{m.pixel_adjust_cursor({ x: cursor.x + 1, y: cursor.y + 1 })}</p>
</div>

<style>
  .source {
    display: grid;
    gap: 0.5rem;
    align-content: start;
  }
  canvas {
    display: block;
    width: min(100%, 384px);
    height: auto;
    background: repeating-conic-gradient(var(--pixel-check-a) 0 25%, var(--pixel-check-b) 0 50%) 0
      0 / 1rem 1rem;
    border: 1px solid var(--border-subtle);
    touch-action: none;
    image-rendering: pixelated;
    cursor: crosshair;
  }
  canvas:focus-visible {
    outline: 3px solid var(--focus-ring);
    outline-offset: 3px;
  }
  p {
    font-size: 0.875rem;
    color: var(--text-secondary);
    margin: 0;
  }
</style>
