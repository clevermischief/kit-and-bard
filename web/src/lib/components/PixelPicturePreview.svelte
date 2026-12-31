<script lang="ts">
  import { m } from "../paraglide/messages.js";
  let { pixels }: { pixels: Uint8ClampedArray } = $props();
  let large = $state<HTMLCanvasElement>(),
    actual = $state<HTMLCanvasElement>();
  $effect(() => {
    const image = new ImageData(new Uint8ClampedArray(pixels), 16, 16);
    for (const canvas of [large, actual]) canvas?.getContext("2d")?.putImageData(image, 0, 0);
  });
</script>

<figure>
  <div class="screens" role="img" aria-label={m.pixel_picture_result()}>
    <canvas class="large" bind:this={large} width="16" height="16" aria-hidden="true"></canvas>
    <canvas bind:this={actual} width="16" height="16" aria-hidden="true"></canvas>
  </div>
  <figcaption>{m.pixel_adjust_preview()}</figcaption>
</figure>

<style>
  figure {
    display: grid;
    gap: 0.5rem;
    margin: 0;
  }
  .screens {
    display: flex;
    gap: 1rem;
    align-items: center;
    padding: 0.75rem;
    background: var(--icon-screen);
    border-radius: var(--radius-md);
    width: fit-content;
  }
  canvas {
    image-rendering: pixelated;
    flex-shrink: 0;
  }
  .large {
    width: 128px;
    height: 128px;
  }
  figcaption {
    font-size: 0.875rem;
    color: var(--text-secondary);
  }
</style>
