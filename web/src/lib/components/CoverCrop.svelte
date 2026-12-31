<script lang="ts">
  // Choosing the part of a picture a cover shows. The whole picture is in sight, and
  // stays kept; the frame is dragged by its corners or its middle, or moved with arrow keys.
  import type { CoverEditorState } from "../cover-editor.svelte";
  import { CARD } from "../cover-design";
  import {
    CORNERS_OF_CROP,
    WHOLE,
    aspectOf,
    cropAspect,
    dragCorner,
    fitCrop,
    isWhole,
    moveCrop,
    type Crop,
    type CropCorner,
    type Layer,
  } from "../cover-layers";
  import { cropCornerLabel } from "../cover-labels";
  import { m } from "../paraglide/messages.js";
  import Button from "./Button.svelte";

  let { editor, layer, several }: { editor: CoverEditorState; layer: Layer; several: boolean } =
    $props();
  const id = $props.id();
  const crop = $derived(layer.crop),
    picture = $derived(layer.source.picture);
  type Keep = "place" | "any" | "square" | "card";
  const KEEPS: Keep[] = ["place", "any", "square", "card"];
  const LABELS: Record<Keep, () => string> = {
    place: m.cover_crop_same,
    any: m.cover_crop_any,
    square: m.cover_crop_square,
    card: m.cover_crop_card,
  };
  // A picture among others starts by keeping its shape, so a layout stays whole.
  // svelte-ignore state_referenced_locally (initial aspect lock for this crop session; user toggles it here)
  let keep = $state<Keep>(several ? "place" : "any");
  let canvas = $state<HTMLCanvasElement>(),
    board = $state<HTMLElement>();
  const ratio = $derived(keep === "any" ? undefined : crop.width / crop.height);

  $effect(() => {
    const g = canvas?.getContext("2d");
    if (!canvas || !g) return;
    const scale = Math.min(1, 1000 / Math.max(picture.image.width, picture.image.height));
    canvas.width = Math.max(1, Math.round(picture.image.width * scale));
    canvas.height = Math.max(1, Math.round(picture.image.height * scale));
    g.imageSmoothingQuality = "high";
    g.drawImage(picture.image, 0, 0, canvas.width, canvas.height);
  });

  function choose(next: Keep) {
    keep = next;
    const wanted = next === "square" ? 1 : next === "card" ? CARD : undefined;
    if (wanted && Math.abs(cropAspect(crop, picture.aspect) / wanted - 1) > 0.01) {
      editor.step();
      editor.putCrop(fitCrop(crop, picture.aspect, wanted));
    }
  }

  let from:
    | { crop: Crop; x: number; y: number; corner: CropCorner | undefined; pointer: number }
    | undefined;
  const change = (start: Crop, corner: CropCorner | undefined, dx: number, dy: number) =>
    corner ? dragCorner(start, corner, dx, dy, ratio) : moveCrop(start, dx, dy);

  function down(event: PointerEvent, corner?: CropCorner) {
    if (from || (event.pointerType === "mouse" && event.button !== 0)) return;
    event.stopPropagation();
    (event.currentTarget as HTMLElement).setPointerCapture(event.pointerId);
    from = { crop, x: event.clientX, y: event.clientY, corner, pointer: event.pointerId };
  }
  function move(event: PointerEvent) {
    if (!from || !board || from.pointer !== event.pointerId) return;
    event.stopPropagation();
    const box = board.getBoundingClientRect(),
      dx = (event.clientX - from.x) / box.width,
      dy = (event.clientY - from.y) / box.height;
    if (dx === 0 && dy === 0) return;
    editor.once("crop");
    editor.putCrop(change(from.crop, from.corner, dx, dy));
  }
  function up(event: PointerEvent) {
    if (from?.pointer === event.pointerId) {
      from = undefined;
      editor.settle();
    }
  }

  const STEPS: Record<string, [number, number]> = {
    ArrowLeft: [-1, 0],
    ArrowRight: [1, 0],
    ArrowUp: [0, -1],
    ArrowDown: [0, 1],
  };
  function key(event: KeyboardEvent, corner?: CropCorner) {
    const step = STEPS[event.key],
      by = event.shiftKey ? 0.1 : 0.01;
    if (!step) return;
    event.preventDefault();
    event.stopPropagation();
    editor.step();
    editor.putCrop(change(crop, corner, step[0] * by, step[1] * by));
  }
</script>

<div class="crop">
  <div class="board" bind:this={board} style={`--aspect:${picture.aspect}`}>
    <canvas bind:this={canvas} aria-hidden="true"></canvas>
    <!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions (keyboard help is aria-describedby, as on the card) -->
    <div
      class="frame"
      role="group"
      tabindex="0"
      aria-label={m.cover_crop_part()}
      aria-describedby={id + "-help"}
      style={`left:${crop.x * 100}%;top:${crop.y * 100}%;width:${crop.width * 100}%;height:${crop.height * 100}%`}
      onkeydown={key}
      onpointerdown={(e) => down(e)}
      onpointermove={move}
      onpointerup={up}
      onpointercancel={up}
    >
      {#each CORNERS_OF_CROP as corner (corner)}
        <button
          type="button"
          class={corner}
          aria-label={cropCornerLabel(corner)}
          onkeydown={(e) => key(e, corner)}
          onpointerdown={(e) => down(e, corner)}
          onpointermove={move}
          onpointerup={up}
          onpointercancel={up}
        ></button>
      {/each}
    </div>
  </div>
  <p id={id + "-help"} class="hint">{m.cover_crop_help()}</p>
  <div class="row" role="group" aria-label={m.cover_crop_shape()}>
    {#each KEEPS as one (one)}<Button
        label={LABELS[one]()}
        pressed={keep === one}
        onclick={() => choose(one)}
      />{/each}
  </div>
  <div class="row">
    <Button
      icon="undo"
      iconOnly
      label={m.pixel_undo()}
      disabled={!editor.undoable}
      onclick={() => editor.undo()}
    />
    <Button
      icon="redo"
      iconOnly
      label={m.pixel_redo()}
      disabled={!editor.redoable}
      onclick={() => editor.redo()}
    />
    <Button
      label={m.cover_crop_whole()}
      disabled={isWhole(crop)}
      onclick={() => {
        editor.step();
        editor.putCrop(several ? fitCrop(WHOLE, picture.aspect, aspectOf(layer)) : WHOLE);
      }}
    />
  </div>
</div>

<style>
  .crop {
    display: grid;
    gap: 0.9rem;
    justify-items: center;
  }
  .board {
    position: relative;
    overflow: hidden;
    width: min(100% - 1.5rem, 30rem, 46dvh * var(--aspect));
    aspect-ratio: var(--aspect);
    border-radius: var(--radius-sm);
  }
  canvas {
    display: block;
    width: 100%;
    height: 100%;
  }
  .frame {
    position: absolute;
    border: 2px solid var(--pixel-thumb-light);
    outline: 100vmax solid color-mix(in srgb, var(--pixel-thumb-dark) 55%, transparent);
    cursor: move;
    touch-action: none;
    user-select: none;
  }
  .frame:focus-visible {
    border: 4px solid var(--focus-ring);
  }
  .frame button {
    position: absolute;
    width: var(--hit-target);
    height: var(--hit-target);
    padding: 0;
    border: 0;
    background: none;
    touch-action: none;
  }
  .frame button::after {
    content: "";
    position: absolute;
    width: 1.1rem;
    height: 1.1rem;
    border: 2px solid var(--pixel-thumb-dark);
    border-radius: 999px;
    background: var(--pixel-thumb-light);
  }
  .frame button:focus-visible {
    outline: none;
  }
  .frame button:focus-visible::after {
    outline: 3px solid var(--focus-ring);
  }
  .top-left {
    left: -2px;
    top: -2px;
    cursor: nwse-resize;
  }
  .top-right {
    right: -2px;
    top: -2px;
    cursor: nesw-resize;
  }
  .bottom-left {
    left: -2px;
    bottom: -2px;
    cursor: nesw-resize;
  }
  .bottom-right {
    right: -2px;
    bottom: -2px;
    cursor: nwse-resize;
  }
  .top-left::after {
    left: 0;
    top: 0;
  }
  .top-right::after {
    right: 0;
    top: 0;
  }
  .bottom-left::after {
    left: 0;
    bottom: 0;
  }
  .bottom-right::after {
    right: 0;
    bottom: 0;
  }
  .row {
    display: flex;
    flex-wrap: wrap;
    justify-content: center;
    gap: 0.5rem;
  }
  .hint {
    color: var(--text-secondary);
    font-size: 0.85rem;
    text-align: center;
  }
</style>
