<script lang="ts">
  // The icon as a player shows it: on a black screen, eight and four times enlarged and
  // at its real size, pixels kept sharp. A moving icon shows image, as its board does.
  import { m } from "../paraglide/messages.js";
  import type { PixelEditor } from "../pixel-editor";

  let {
    editor,
    version,
    image = "",
  }: { editor: PixelEditor; version: number; image?: string } = $props();
  const SCALES = [8, 4, 1] as const;
  let canvases = $state<HTMLCanvasElement[]>([]);

  $effect(() => {
    void version;
    const side = editor.doc.side;
    const image = new ImageData(new Uint8ClampedArray(editor.pixels()), side, side);
    for (const c of canvases) c.getContext("2d")?.putImageData(image, 0, 0);
  });
</script>

<figure class="preview">
  <div class="screens">
    {#each SCALES as scale, i (scale)}
      <span
        class="screen"
        style={`--px:${editor.doc.side * scale}px`}
        role="img"
        aria-label={scale === 1 ? m.pixel_preview_actual() : m.pixel_preview_scaled({ scale })}
      >
        {#if image}<img src={image} alt="" width={editor.doc.side} height={editor.doc.side} />
        {:else}<canvas
            bind:this={canvases[i]}
            width={editor.doc.side}
            height={editor.doc.side}
            aria-hidden="true"
          ></canvas>{/if}
      </span>
    {/each}
  </div>
  <figcaption>{m.pixel_preview_caption()}</figcaption>
</figure>

<style>
  .preview {
    display: grid;
    gap: 0.5rem;
    margin: 0;
  }
  .screens {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.75rem;
  }
  .screen {
    display: grid;
    place-items: center;
    padding: 0.5rem;
    border-radius: var(--radius-md);
    background: var(--icon-screen);
  }
  canvas,
  img {
    display: block;
    width: var(--px);
    height: var(--px);
    image-rendering: pixelated;
  }
  figcaption {
    color: var(--text-secondary);
    font-size: 0.85rem;
  }
</style>
