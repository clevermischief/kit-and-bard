<script lang="ts">
  // The card in the cover editor, drawn as it will be. One finger or the mouse drags the
  // picture or words under it, and two fingers size them and turn a picture; arrow keys, + and − do the same.
  import type { CoverEditorState } from "../cover-editor.svelte";
  import { CARD, resizeAbout, type Box, type Place } from "../cover-design";
  import { drawDesign } from "../cover-draw";
  import { keepTurn, layerAt, layerBox, settled, snapTurn } from "../cover-layers";
  import type { CoverWork } from "../cover-store";
  import { loadFonts, textBox } from "../cover-words";
  import { m } from "../paraglide/messages.js";
  import Button from "./Button.svelte";

  let { editor, work }: { editor: CoverEditorState; work: CoverWork } = $props();
  let canvas = $state<HTMLCanvasElement>(),
    across = $state(0),
    lettered = $state(0),
    outline = $state<Box & { turn: number }>();
  const id = $props.id();
  const words = $derived(editor.tool === "words" ? editor.text : undefined);

  // The words are drawn at once and again when their letters have arrived.
  $effect(() => {
    void loadFonts(work.texts, work.mark).then(() => lettered++);
  });

  $effect(() => {
    void lettered;
    if (!canvas || across === 0) return;
    canvas.width = Math.round(across * Math.min(2, devicePixelRatio));
    canvas.height = Math.round(canvas.width / CARD);
    const g = canvas.getContext("2d");
    if (!g) return;
    drawDesign(g, work);
    const marked =
      !words && editor.tool === "picture" && work.layers.length > 1 ? editor.layer : undefined;
    const box = words ? textBox(g, words) : marked && layerBox(marked, canvas.width, canvas.height),
      k = 100 / canvas.width,
      down = 100 / canvas.height;
    outline = box && {
      x: box.x * k,
      y: box.y * down,
      width: box.width * k,
      height: box.height * down,
      turn: marked?.turn ?? 0,
    };
  });

  // What a drag moves: the chosen words while the Words tool is open, otherwise the picture.
  const held = $derived<Place>(
    words ? { x: words.x, y: words.y, width: words.size } : editor.layer.place,
  );
  function put(place: Place, turn: number) {
    if (!words && turn !== editor.layer.turn)
      editor.putLayer(settled({ ...editor.layer, turn }, place));
    else if (words) editor.putText({ ...words, x: place.x, y: place.y, size: place.width });
    else editor.put(place);
  }

  // A gesture starts over, from where things are, each time a finger comes or goes.
  interface Point {
    x: number;
    y: number;
  }
  const fingers = new Map<number, Point>(); // eslint-disable-line svelte/prefer-svelte-reactivity -- only the handlers read it
  let from: { place: Place; at: Point; apart: number; angle: number; turn: number } | undefined,
    moved = false,
    turning = false;

  function grip(): { at: Point; apart: number; angle: number } {
    const [a, b] = [...fingers.values()];
    if (!a) return { at: { x: 0, y: 0 }, apart: 0, angle: 0 };
    return b
      ? {
          at: { x: (a.x + b.x) / 2, y: (a.y + b.y) / 2 },
          apart: Math.hypot(a.x - b.x, a.y - b.y),
          angle: (Math.atan2(b.y - a.y, b.x - a.x) * 180) / Math.PI,
        }
      : { at: a, apart: 0, angle: 0 };
  }
  function restart() {
    from = fingers.size
      ? { place: held, turn: words ? 0 : editor.layer.turn, ...grip() }
      : undefined;
    turning = false;
  }

  // choose picks up the words under a finger, the topmost first, or the picture. While the Words
  // tool is open a finger elsewhere on the card still moves the chosen words.
  function choose(event: PointerEvent) {
    const g = canvas?.getContext("2d"),
      frame = canvas?.getBoundingClientRect();
    if (!g || !frame) return;
    const k = g.canvas.width / frame.width,
      x = (event.clientX - frame.left) * k,
      y = (event.clientY - frame.top) * k,
      slack = 8 * k;
    const hit = work.texts.findLastIndex((text) => {
      const box = textBox(g, text);
      return (
        x >= box.x - slack &&
        x <= box.x + box.width + slack &&
        y >= box.y - slack &&
        y <= box.y + box.height + slack
      );
    });
    if (hit >= 0) {
      editor.tool = "words";
      editor.chosen = hit;
      return;
    }
    if (words) return;
    const under = layerAt(work.layers, x / g.canvas.width, y / g.canvas.height);
    if (under >= 0) editor.picked = under;
  }

  function down(event: PointerEvent) {
    if (event.pointerType === "mouse" && event.button !== 0) return;
    (event.currentTarget as HTMLElement).setPointerCapture(event.pointerId);
    if (fingers.size === 0) {
      moved = false;
      choose(event);
    }
    fingers.set(event.pointerId, { x: event.clientX, y: event.clientY });
    restart();
  }

  function move(event: PointerEvent) {
    if (!from || !canvas || !fingers.has(event.pointerId)) return;
    fingers.set(event.pointerId, { x: event.clientX, y: event.clientY });
    const frame = canvas.getBoundingClientRect(),
      now = grip(),
      dx = now.at.x - from.at.x,
      dy = now.at.y - from.at.y;
    if (
      !moved &&
      Math.hypot(dx, dy) < 3 &&
      Math.abs(now.apart - from.apart) < 3 &&
      Math.abs(keepTurn(now.angle - from.angle)) < 5
    )
      return; // a tap is not a drag
    if (!moved) {
      moved = true;
      editor.step();
    }
    let place = from.place,
      turn = from.turn;
    if (from.apart > 0) {
      const { least, most } = editor.sizes,
        width = Math.min(most, Math.max(least, (place.width * now.apart) / from.apart));
      place = resizeAbout(
        place,
        width,
        (from.at.x - frame.left) / frame.width,
        (from.at.y - frame.top) / frame.height,
      );
      // Two fingers that only pinch never turn anything: a turn has to be meant.
      const twist = keepTurn(now.angle - from.angle);
      turning ||= !words && Math.abs(twist) > 10;
      if (turning) turn = snapTurn(from.turn + twist);
    }
    put({ ...place, x: place.x + dx / frame.width, y: place.y + dy / frame.height }, turn);
  }

  function up(event: PointerEvent) {
    if (fingers.delete(event.pointerId)) restart();
  }

  function key(event: KeyboardEvent) {
    const by = event.shiftKey ? 0.1 : 0.01,
      place = held;
    // Nothing settles here: a key moves by less than the settling distance, so it would never get away.
    const moves: Record<string, Place> = {
      ArrowLeft: { ...place, x: place.x - by },
      ArrowRight: { ...place, x: place.x + by },
      ArrowUp: { ...place, y: place.y - by },
      ArrowDown: { ...place, y: place.y + by },
      "+": { ...place, width: place.width * 1.05 },
      "=": { ...place, width: place.width * 1.05 },
      "-": { ...place, width: place.width / 1.05 },
    };
    const next = moves[event.key];
    if (!next || event.ctrlKey || event.metaKey || event.altKey) return;
    event.preventDefault();
    editor.step();
    if (words) editor.putText({ ...words, x: next.x, y: next.y, size: next.width }, false);
    else editor.put(next, false);
  }
</script>

<div class="stage">
  <Button
    icon="undo"
    iconOnly
    label={m.pixel_undo()}
    disabled={!editor.undoable}
    onclick={() => editor.undo()}
  />
  <!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions (keyboard help is aria-describedby, as on the pixel board) -->
  <div
    class="card"
    role="group"
    tabindex="0"
    aria-label={m.cover_editor_card()}
    aria-describedby={id + "-help"}
    bind:clientWidth={across}
    onkeydown={key}
    onpointerdown={down}
    onpointermove={move}
    onpointerup={up}
    onpointercancel={up}
  >
    <canvas bind:this={canvas} aria-hidden="true"></canvas>
    {#if outline}<span
        class="outline"
        style={`left:${outline.x}%;top:${outline.y}%;width:${outline.width}%;height:${outline.height}%;rotate:${outline.turn}deg`}
      ></span>{/if}
  </div>
  <Button
    icon="redo"
    iconOnly
    label={m.pixel_redo()}
    disabled={!editor.redoable}
    onclick={() => editor.redo()}
  />
</div>
<p id={id + "-help"} class="help">
  {words ? m.cover_editor_words_help() : m.cover_editor_card_help()}
</p>

<style>
  /* The card stays in sight while the tools scroll under it, and covers the sheet's padding above it. */
  .stage {
    position: sticky;
    top: -1.1rem;
    z-index: 1;
    margin-top: -1.1rem;
    padding-block: 1.1rem 0.5rem;
    background: var(--bg-page);
    display: flex;
    align-items: flex-end;
    justify-content: center;
    gap: 0.75rem;
  }
  .card {
    position: relative;
    height: var(--cover-height);
    aspect-ratio: 640 / 1014;
    overflow: hidden;
    border-radius: var(--radius-md);
    box-shadow: 0 2px 10px var(--illustration-shadow);
    cursor: grab;
    touch-action: none;
    user-select: none;
  }
  .card:active {
    cursor: grabbing;
  }
  .card:focus-visible {
    outline: 3px solid var(--focus-ring);
    outline-offset: 4px;
  }
  canvas {
    display: block;
    width: 100%;
    height: 100%;
  }
  .outline {
    position: absolute;
    border: 2px dashed var(--pixel-thumb-light);
    box-shadow: 0 0 0 1px var(--pixel-thumb-dark);
    border-radius: var(--radius-sm);
    pointer-events: none;
  }
  .help {
    color: var(--text-secondary);
    font-size: 0.85rem;
    text-align: center;
  }
</style>
