<script lang="ts">
  import type { Snippet } from "svelte";

  // A page with nothing to show yet: a picture, what is missing in a few words, one line
  // of help and the next step as a button. "hero" is the welcome scene, "kit" the empty-state
  // spot, and "unavailable" the quiet placeholder when players cannot be reached.
  let {
    title,
    art = "kit",
    children,
    actions,
  }: {
    title: string;
    art?: "kit" | "hero" | "unavailable";
    children?: Snippet;
    actions?: Snippet;
  } = $props();
</script>

<div class="empty-state" class:hero={art === "hero"}>
  {#if art === "hero"}<img src="/hero.svg" alt="" width="1200" height="720" />
  {:else if art === "unavailable"}<img src="/unavailable.svg" alt="" width="360" height="360" />
  {:else}<img src="/kit.svg" alt="" width="360" height="360" />{/if}
  <div class="copy">
    <h3>{title}</h3>
    {#if children}<p>{@render children()}</p>{/if}
    {#if actions}<div class="actions">{@render actions()}</div>{/if}
  </div>
</div>

<style>
  .empty-state {
    display: grid;
    justify-items: center;
    gap: 0.75rem;
    max-width: 34rem;
    margin: 1rem auto;
    padding: 1.5rem 1.25rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-lg);
    background: var(--bg-surface);
    text-align: center;
  }
  img {
    width: 9rem;
    height: auto;
    filter: brightness(var(--art-brightness, 1));
  }
  .hero {
    padding: 0 0 1.5rem;
    overflow: hidden;
    box-shadow: var(--shadow-raised);
  }
  .hero img {
    width: 100%;
    aspect-ratio: 5 / 3;
    object-fit: cover;
  }
  .copy {
    display: grid;
    justify-items: center;
    gap: 0.5rem;
    padding-inline: 1.25rem;
  }
  h3 {
    font-family: var(--font-heading);
    font-size: 1.3rem;
    font-weight: 700;
    letter-spacing: -0.02em;
    line-height: 1.25;
  }
  p {
    color: var(--text-secondary);
    max-width: 28rem;
  }
  .actions {
    display: flex;
    flex-wrap: wrap;
    justify-content: center;
    gap: 0.6rem;
    margin-top: 0.5rem;
  }
  @media (max-width: 639px) {
    .empty-state {
      margin-block: 0.5rem;
    }
    .actions {
      display: grid;
      width: 100%;
    }
    .actions :global(.kb-button) {
      width: 100%;
      min-height: 3rem;
      font-size: 1rem;
    }
  }
</style>
