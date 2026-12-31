<script lang="ts">
  // A small square of one of a cover's pictures, to choose it by.
  import type { Layer } from "../cover-layers";
  import { viewOf } from "../cover-draw";

  let { layer }: { layer: Layer } = $props();
  let canvas = $state<HTMLCanvasElement>();

  $effect(() => {
    const g = canvas?.getContext("2d"),
      { image } = viewOf(layer);
    if (!g) return;
    const side = Math.min(image.width, image.height);
    g.imageSmoothingQuality = "high";
    g.clearRect(0, 0, 112, 112);
    g.drawImage(
      image,
      (image.width - side) / 2,
      (image.height - side) / 2,
      side,
      side,
      0,
      0,
      112,
      112,
    );
  });
</script>

<canvas bind:this={canvas} width="112" height="112" aria-hidden="true"></canvas>

<style>
  canvas {
    display: block;
    width: 100%;
    height: 100%;
  }
</style>
