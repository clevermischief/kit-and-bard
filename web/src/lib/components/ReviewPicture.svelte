<script lang="ts">
  // One review picture on screen. The countdown plays once when its turn comes and
  // again on a tap; with reduced motion it holds its last frame until tapped.
  import { m } from "../paraglide/messages.js";
  import { drawPicture, drawVideoCover, startCountdown } from "../review/render";
  import { play } from "../review/share";
  import { spoken, type Shape } from "../review/pen";
  import type { ReviewCard, Scene } from "../review/scene";

  let {
    card,
    scene,
    shape = "post",
    active = false,
    small = false,
    cover = false,
  }: {
    card: ReviewCard;
    scene: Scene;
    shape?: Shape;
    active?: boolean;
    small?: boolean;
    cover?: boolean;
  } = $props();
  let canvas: HTMLCanvasElement;
  let words = $state("");
  let width = $state(0);
  let running: AbortController | null = null;
  const still = matchMedia("(prefers-reduced-motion: reduce)");
  let moves = $derived(card === "countdown" && !small && !cover);
  let pixels = $derived(Math.min(1080, Math.round(width * Math.min(3, devicePixelRatio || 1))));

  function draw() {
    words = spoken(
      cover
        ? drawVideoCover(canvas, scene, shape, pixels)
        : drawPicture(canvas, card, scene, shape, pixels),
    );
  }

  async function replay() {
    running?.abort();
    const current = new AbortController();
    running = current;
    const run = startCountdown(canvas, scene, shape, Math.min(720, pixels));
    await play(run.draw, current.signal, () => {}).catch(() => {});
    if (running === current) {
      running = null;
      draw();
    }
  }

  $effect(() => {
    if (!width) return;
    draw();
    if (moves && active && !still.matches) void replay();
    return () => {
      running?.abort();
      running = null;
    };
  });
</script>

<div class="picture {shape}" class:small bind:clientWidth={width}>
  <div class="drawing" role="img" aria-label={words} aria-hidden={small || undefined}>
    <canvas bind:this={canvas}></canvas>
  </div>
  {#if moves}<button
      type="button"
      class="again"
      aria-label={m.review_play_countdown()}
      onclick={() => void replay()}
    ></button>{/if}
</div>

<style>
  .picture {
    position: relative;
    width: 100%;
    border-radius: var(--radius-md);
    overflow: hidden;
    background: var(--bg-surface-raised);
    aspect-ratio: 360 / 450;
  }
  .story {
    aspect-ratio: 360 / 640;
  }
  .square {
    aspect-ratio: 1;
  }
  .small {
    border-radius: var(--radius-sm);
  }
  .drawing {
    height: 100%;
  }
  canvas {
    display: block;
    width: 100%;
    height: 100%;
  }
  .again {
    position: absolute;
    inset: 0;
    width: 100%;
  }
</style>
