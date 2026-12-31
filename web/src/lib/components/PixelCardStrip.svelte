<script lang="ts">
  // The draft's chapters in Pixel Lab: each with its icon, the chosen one marked. The
  // icon Save and use makes goes on the chosen chapter.
  import { m } from "../paraglide/messages.js";
  import type { BuilderDraftView } from "../api/types.gen";
  import { chapterImage } from "../pixel-card";
  import PixelIcon from "./PixelIcon.svelte";

  let {
    view,
    chapter,
    onselect,
  }: { view: BuilderDraftView; chapter: number; onselect: (n: number) => void } = $props();
</script>

<div class="strip">
  <h3>{view.draft.title || m.builder_draft_untitled()}</h3>
  <ol aria-label={m.pixel_card_chapters()}>
    {#each view.draft.items as item, i (i)}
      {@const n = i + 1}
      {@const image = chapterImage(view, n)}
      <li>
        <button
          type="button"
          class:chosen={n === chapter}
          aria-pressed={n === chapter}
          onclick={() => onselect(n)}
          aria-label={m.pixel_card_chapter({ n, title: item.title || m.builder_draft_untitled() })}
        >
          <span class="icon">
            {#if image}<PixelIcon src={image} size={32} />{:else}<span
                class="none"
                aria-hidden="true"
              ></span>{/if}
          </span>
          <span class="n" aria-hidden="true">{n}</span>
        </button>
      </li>
    {/each}
  </ol>
</div>

<style>
  .strip {
    display: grid;
    gap: 0.5rem;
    min-width: 0;
  }
  h3 {
    font-family: var(--font-heading);
    font-size: 1.05rem;
    font-weight: 700;
    overflow-wrap: anywhere;
  }
  ol {
    display: flex;
    gap: 0.4rem;
    list-style: none;
    margin: 0;
    padding: 0 0 0.4rem;
    overflow-x: auto;
    overscroll-behavior-x: contain;
  }
  button {
    display: grid;
    justify-items: center;
    gap: 0.15rem;
    min-width: var(--hit-target);
    padding: 0.3rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
    background: var(--bg-surface);
    color: var(--text-secondary);
  }
  button.chosen {
    outline: 3px solid var(--accent-kit);
    outline-offset: 1px;
    color: var(--text-primary);
  }
  .icon {
    display: grid;
    place-items: center;
    width: 2.25rem;
    height: 2.25rem;
    border-radius: var(--radius-sm);
    background: var(--icon-screen);
  }
  .none {
    width: 32px;
    height: 32px;
  }
  .n {
    font-size: var(--font-size-min);
    font-weight: 600;
  }
</style>
