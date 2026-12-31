<script lang="ts">
  // The pictures on a cover: how several are laid out, and for the chosen one its size,
  // place, crop, turn, flip and shape. Everything here only says how a picture is shown.
  import type { CoverEditorState } from "../cover-editor.svelte";
  import { EDGES, atEdge, edgeY, fillWidth, wholeWidth, widths, type Edge } from "../cover-design";
  import {
    LAYOUTS,
    MAX_LAYERS,
    SHAPES,
    arrange,
    fromUpright,
    keepTurn,
    layoutOf,
    layoutsFor,
    placeOf,
    settled,
    shownAspect,
    snapTurn,
  } from "../cover-layers";
  import { layoutLabel, shapeLabel } from "../cover-labels";
  import type { CoverWork } from "../cover-store";
  import { m } from "../paraglide/messages.js";
  import Button from "./Button.svelte";
  import CoverThumb from "./CoverThumb.svelte";

  let {
    editor,
    work,
    onsource,
  }: { editor: CoverEditorState; work: CoverWork; onsource: (mode: "add" | "replace") => void } =
    $props();
  const layers = $derived(work.layers),
    count = $derived(layers.length),
    index = $derived(editor.index),
    layer = $derived(editor.layer);
  const aspect = $derived(shownAspect(layer)),
    place = $derived(placeOf(layer)),
    range = $derived(widths(aspect));
  const layout = $derived(layoutOf(layers)),
    straight = $derived(layer.turn % 90 === 0);
  const EDGE_LABELS: Record<Edge, () => string> = {
    top: m.cover_editor_top,
    middle: m.cover_editor_middle,
    bottom: m.cover_editor_bottom,
  };

  // The slider's steps grow with the picture, so small sizes are as easy to set as large ones.
  const size = $derived(Math.log(place.width));
  function slide(value: number) {
    editor.once("picture size");
    editor.put(fromUpright(layer, { ...place, width: Math.exp(value) }), false);
  }
  function turn(degrees: number) {
    editor.putLayer(settled({ ...layer, turn: keepTurn(degrees) }, layer.place, false));
  }
  // A quarter turn keeps the picture's own size and middle.
  function quarter() {
    editor.step();
    turn(layer.turn + 90);
  }
  function aslant(degrees: number) {
    editor.once("picture turn");
    turn(snapTurn(degrees));
  }

  const centred = (width: number) => ({ x: 0.5, y: 0.5, width });
  const isSize = (width: number) =>
    Math.abs(place.width - width) < 0.001 &&
    Math.abs(place.x - 0.5) < 0.001 &&
    Math.abs(place.y - 0.5) < 0.001;
</script>

<section aria-label={m.builder_cover_picture()}>
  {#if count > 1}
    <div class="strip" role="group" aria-label={m.cover_pictures_which()}>
      {#each layers as one, i (i)}
        <button
          type="button"
          class="thumb"
          aria-pressed={i === index}
          aria-label={m.cover_pictures_number({ number: i + 1 })}
          onclick={() => (editor.picked = i)}
        >
          <CoverThumb layer={one} />
        </button>
      {/each}
    </div>
  {/if}
  <div class="row">
    <Button
      icon="plus"
      label={m.cover_pictures_add()}
      disabled={count >= MAX_LAYERS}
      onclick={() => onsource("add")}
    />
    <Button
      variant="quiet"
      icon="swap"
      label={m.pixel_picture_another()}
      onclick={() => onsource("replace")}
    />
    {#if count > 1}<Button
        variant="danger"
        label={m.cover_pictures_remove()}
        onclick={() => editor.removeLayer()}
      />{/if}
  </div>
  {#if count > 1}
    <h3>{m.cover_layout()}</h3>
    <div class="row" role="group" aria-label={m.cover_layout()}>
      {#each LAYOUTS.filter((one) => layoutsFor(count).includes(one)) as one (one)}
        <Button
          label={layoutLabel(one)}
          pressed={layout === one}
          onclick={() => editor.putLayers(arrange(layers, one))}
        />
      {/each}
    </div>
    <div class="row">
      <Button
        icon="earlier"
        label={m.cover_pictures_earlier()}
        disabled={index === 0}
        onclick={() => editor.swap(-1)}
      />
      <Button
        icon="later"
        label={m.cover_pictures_later()}
        disabled={index === count - 1}
        onclick={() => editor.swap(1)}
      />
      {#if !layout || layout === "pile"}<Button
          icon="up"
          label={m.cover_pictures_front()}
          disabled={index === count - 1}
          onclick={() => editor.toFront()}
        />{/if}
    </div>
    <h3>{m.cover_pictures_number({ number: index + 1 })}</h3>
  {/if}
  <label class="slide">
    {m.cover_editor_size()}
    <input
      type="range"
      min={Math.log(range.least)}
      max={Math.log(range.most)}
      step="0.005"
      value={size}
      aria-valuetext={m.cover_editor_size_value({ percent: Math.round(place.width * 100) })}
      oninput={(e) => slide(Number(e.currentTarget.value))}
      onchange={() => editor.settle()}
    />
  </label>
  {#if straight}
    <div class="row">
      <Button
        label={m.cover_editor_whole()}
        pressed={isSize(wholeWidth(aspect))}
        onclick={() => editor.place(centred(wholeWidth(aspect)))}
      />
      <Button
        label={m.cover_editor_fill()}
        pressed={isSize(fillWidth(aspect))}
        onclick={() => editor.place(centred(fillWidth(aspect)))}
      />
    </div>
    <!-- As tall as the card, the picture is at every edge at once: there is nothing to choose. -->
    {#if !EDGES.every((edge) => atEdge(edge, place, aspect))}
      <div class="row" role="group" aria-label={m.cover_editor_where()}>
        {#each EDGES as edge (edge)}
          <Button
            label={EDGE_LABELS[edge]()}
            pressed={atEdge(edge, place, aspect)}
            onclick={() => editor.place({ ...place, x: 0.5, y: edgeY(edge, place, aspect) })}
          />
        {/each}
      </div>
    {/if}
  {/if}
  <div class="row">
    <Button icon="crop" label={m.cover_crop()} onclick={() => (editor.cropping = true)} />
    <Button
      icon="flip"
      label={m.cover_flip()}
      pressed={layer.flip}
      onclick={() => {
        editor.step();
        editor.putLayer({ ...layer, flip: !layer.flip });
      }}
    />
    <Button icon="refresh" label={m.cover_turn_quarter()} onclick={() => quarter()} />
  </div>
  <label class="slide">
    {m.cover_turn()}
    <input
      type="range"
      min="-180"
      max="180"
      step="1"
      value={layer.turn}
      aria-valuetext={m.cover_turn_value({ degrees: Math.round(layer.turn) })}
      oninput={(e) => aslant(Number(e.currentTarget.value))}
      onchange={() => editor.settle()}
    />
  </label>
  {#if layer.turn !== 0}<div>
      <Button
        variant="quiet"
        label={m.cover_turn_straight()}
        onclick={() => {
          editor.step();
          turn(0);
        }}
      />
    </div>{/if}
  <h3>{m.cover_shape()}</h3>
  <div class="row" role="group" aria-label={m.cover_shape()}>
    {#each SHAPES as shape (shape)}<Button
        label={shapeLabel(shape)}
        pressed={layer.shape === shape}
        onclick={() => editor.shape(shape)}
      />{/each}
  </div>
</section>

<style>
  section {
    display: grid;
    gap: 0.7rem;
  }
  h3 {
    font-size: 0.9rem;
    font-weight: 700;
    margin-top: 0.3rem;
  }
  .row {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.5rem;
  }
  .strip {
    display: flex;
    gap: 0.5rem;
    overflow-x: auto;
    padding: 4px;
  }
  .thumb {
    flex: none;
    width: 3.5rem;
    height: 3.5rem;
    padding: 0;
    overflow: hidden;
    border: 2px solid var(--border-subtle);
    border-radius: var(--radius-md);
    background: var(--bg-surface);
    cursor: pointer;
  }
  .thumb[aria-pressed="true"] {
    border-color: var(--accent-kit);
    outline: 2px solid var(--accent-kit);
  }
  .slide {
    display: grid;
    gap: 0.2rem;
    font-size: 0.9rem;
  }
  .slide input {
    width: 100%;
    min-height: var(--hit-target);
    accent-color: var(--accent-kit);
  }
</style>
