<script lang="ts">
  // Ready-made covers: Yoto's pictures in eight colours, filtered by colour. Surprise me
  // picks one at random from those shown.
  import type { BuilderCover } from "../api/types.gen";
  import { coverColour, coverLabel } from "../builder-covers";
  import { randomIndex } from "../shuffle";
  import { m } from "../paraglide/messages.js";
  import Sheet from "./Sheet.svelte";
  import Button from "./Button.svelte";

  let {
    covers,
    chosen,
    editing,
    onchoose,
    onclose,
  }: {
    covers: BuilderCover[];
    chosen: string;
    editing: boolean;
    onchoose: (name: string) => void;
    onclose: () => void;
  } = $props();
  let colour = $state("");
  const colours = $derived([...new Set(covers.map((cover) => cover.colour))]);
  const shown = $derived(colour ? covers.filter((cover) => cover.colour === colour) : covers);

  function surprise() {
    const pick = shown[randomIndex(shown.length)];
    if (pick) onchoose(pick.name);
  }
</script>

<Sheet title={m.builder_cover_title()} size="wide" {onclose}>
  <div class="chips" role="group" aria-label={m.builder_cover_colours()}>
    <button type="button" aria-pressed={colour === ""} onclick={() => (colour = "")}>
      {m.builder_cover_all()}
    </button>
    {#each colours as name (name)}
      <button type="button" aria-pressed={colour === name} onclick={() => (colour = name)}>
        {coverColour(name)}
      </button>
    {/each}
  </div>
  <ul>
    {#each shown as cover (cover.name)}
      <li>
        <button
          type="button"
          class="cover"
          aria-pressed={chosen === cover.name}
          aria-label={coverLabel(cover.name)}
          title={coverLabel(cover.name)}
          onclick={() => onchoose(cover.name)}
        >
          {#if cover.image}<img
              src={cover.image}
              alt=""
              loading="lazy"
              referrerpolicy="no-referrer"
            />{/if}
        </button>
      </li>
    {/each}
  </ul>
  {#snippet footer()}
    <Button
      variant="primary"
      icon="refresh"
      label={m.builder_cover_surprise()}
      disabled={shown.length === 0}
      onclick={surprise}
    />
    <Button
      label={editing ? m.builder_cover_unset_keep() : m.builder_cover_unset_random()}
      disabled={chosen === ""}
      onclick={() => onchoose("")}
    />
  {/snippet}
</Sheet>

<style>
  .chips {
    display: flex;
    gap: var(--space-2);
    overflow-x: auto;
    scrollbar-width: none;
    margin-bottom: var(--space-3);
    padding-block: 2px;
  }
  .chips button {
    flex: none;
    padding: 0.35rem 0.85rem;
    border: 1px solid var(--border-subtle);
    border-radius: 999px;
    background: var(--bg-surface);
    color: var(--text-primary);
    font-size: 0.85rem;
    font-weight: 550;
  }
  .chips button[aria-pressed="true"] {
    border-color: var(--accent-kit);
    background: var(--accent-kit);
    color: var(--text-on-accent);
  }
  ul {
    list-style: none;
    padding: 0;
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(5.5rem, 1fr));
    gap: 0.5rem;
  }
  .cover {
    display: block;
    width: 100%;
    aspect-ratio: 250 / 396;
    padding: 0;
    overflow: hidden;
    border: 2px solid transparent;
    border-radius: var(--radius-md);
    background: var(--bg-surface-raised);
  }
  .cover[aria-pressed="true"] {
    border-color: var(--accent-kit);
    box-shadow: 0 0 0 2px var(--accent-kit);
  }
  img {
    display: block;
    width: 100%;
    height: 100%;
    object-fit: cover;
    filter: brightness(var(--art-brightness, 1));
  }
  @media (max-width: 639px) {
    ul {
      grid-template-columns: repeat(4, minmax(0, 1fr));
    }
  }
</style>
