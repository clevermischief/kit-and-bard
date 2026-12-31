<script lang="ts">
  // A 16x16 card icon as the player shows it: a ring of dots while it loads, then the icon, or a
  // face when it cannot be loaded (our drawing of the player's "artwork couldn't load" face).
  import { m } from "../paraglide/messages.js";
  let { src, size = 36, lazy = false }: { src: string; size?: number; lazy?: boolean } = $props();
  let phase = $state<"loading" | "ready" | "failed">("loading");
  let image = $state<HTMLImageElement>();
  const DOTS = [0, 0.125, 0.25, 0.375, 0.5, 0.625, 0.75, 0.875];

  $effect(() => {
    void src;
    phase = "loading";
    // A cached image can finish before the load handler is attached.
    if (image?.complete) phase = image.naturalWidth > 0 ? "ready" : "failed";
  });
</script>

<span class="pixel-icon" style={`--size:${size}px`}>
  <img
    bind:this={image}
    {src}
    loading={lazy ? "lazy" : "eager"}
    alt=""
    class:shown={phase === "ready"}
    onload={() => (phase = "ready")}
    onerror={() => (phase = "failed")}
  />
  {#if phase === "loading"}
    <span class="dots" role="img" aria-label={m.icon_loading()}>
      {#each DOTS as turn (turn)}<i style={`--turn:${turn}turn;--fade:${0.3 + turn * 0.7}`}
        ></i>{/each}
    </span>
  {:else if phase === "failed"}
    <svg
      class="missing"
      viewBox="0 0 16 16"
      role="img"
      aria-label={m.icon_missing()}
      shape-rendering="crispEdges"
    >
      <title>{m.icon_missing()}</title>
      <path class="face" d="M3 1h10v1h1v1h1v10h-1v1h-1v1H3v-1H2v-1H1V3h1V2h1z" />
      <path
        class="feature"
        d="M5 5h2v2H5zM9 5h2v2H9zM4 9h1v1h1v1h4v-1h1V9h1v1h-1v1h-1v1H6v-1H5v-1H4z"
      />
    </svg>
  {/if}
</span>

<style>
  .pixel-icon {
    position: relative;
    display: inline-grid;
    place-items: center;
    width: var(--size);
    height: var(--size);
    flex: none;
  }
  img {
    position: absolute;
    inset: 0;
    width: 100%;
    height: 100%;
    object-fit: contain;
    image-rendering: pixelated;
    opacity: 0;
  }
  img.shown {
    opacity: 1;
  }
  .dots {
    position: relative;
    width: 70%;
    height: 70%;
    animation: spin 1.2s steps(8) infinite;
  }
  .dots i {
    position: absolute;
    top: 50%;
    left: 50%;
    width: 16%;
    height: 16%;
    margin: -8%;
    border-radius: 50%;
    background: var(--text-secondary);
    transform: rotate(var(--turn)) translateY(-260%);
    opacity: var(--fade);
  }
  .missing {
    width: 100%;
    height: 100%;
  }
  .face {
    fill: var(--icon-missing);
  }
  .feature {
    fill: var(--bg-surface);
  }
  @keyframes spin {
    to {
      transform: rotate(1turn);
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .dots {
      animation: none;
    }
  }
</style>
