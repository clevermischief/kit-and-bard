<script lang="ts">
  // The covers behind the words. Changing them never changes a number.
  import { m } from "../paraglide/messages.js";
  import { matchingLibraryCards } from "../library";
  import { coverOf } from "../review/art";
  import { backgroundIDs, type TileSize } from "../review/scene";
  import type { ReviewSession } from "../review/session.svelte";
  import Button from "./Button.svelte";
  import Icon from "./Icon.svelte";
  import ReviewPicture from "./ReviewPicture.svelte";
  import Sheet from "./Sheet.svelte";

  let { session, onclose }: { session: ReviewSession; onclose: () => void } = $props();
  const sizes: [TileSize, () => string][] = [
    ["small", m.review_tile_small],
    ["medium", m.review_tile_medium],
    ["large", m.review_tile_large],
  ];
  let adding = $state(false),
    search = $state("");
  let ids = $derived(session.scene ? backgroundIDs(session.scene) : []);
  let found = $derived(
    matchingLibraryCards([...session.library.values()], search)
      .filter((card) => art(card.id) && !ids.includes(card.id))
      .slice(0, 24),
  );
  let sheet: Sheet;
  const art = (id: string) => coverOf(session.library.get(id));
  const title = (id: string) => session.library.get(id)?.title ?? "";
</script>

<Sheet bind:this={sheet} title={m.review_covers_title()} size="wide" {onclose}>
  {#if session.scene}<div class="preview">
      <ReviewPicture card="summary" scene={session.scene} />
    </div>{/if}
  <p class="help">{session.choices.titles ? m.review_covers_help() : m.review_covers_off()}</p>
  {#if session.choices.titles}
    <ul class="covers">
      {#each ids as id (id)}
        <li>
          <img src={art(id)} alt={title(id)} loading="lazy" />
          <button
            type="button"
            class="remove"
            aria-label={m.review_cover_remove({ title: title(id) })}
            disabled={ids.length === 1}
            onclick={() => void session.change({ covers: ids.filter((other) => other !== id) })}
          >
            <span><Icon name="close" size="0.9rem" /></span>
          </button>
        </li>
      {/each}
      <li>
        <button type="button" class="add" aria-expanded={adding} onclick={() => (adding = !adding)}>
          <Icon name="plus" />{m.review_cover_add()}
        </button>
      </li>
    </ul>
    {#if adding}
      <input
        class="search"
        type="search"
        bind:value={search}
        maxlength="128"
        aria-label={m.review_cover_search()}
        placeholder={m.review_cover_search()}
      />
      <ul class="covers">
        {#each found as card (card.id)}
          <li>
            <button
              type="button"
              class="pick"
              aria-label={m.review_cover_use({ title: card.title })}
              title={card.title}
              onclick={() => void session.change({ covers: [card.id, ...ids] })}
            >
              <img src={art(card.id)} alt="" loading="lazy" />
            </button>
          </li>
        {/each}
      </ul>
    {/if}
  {/if}
  <fieldset>
    <legend>{m.review_tile_size()}</legend>
    {#each sizes as [size, label] (size)}<label>
        <input
          type="radio"
          name="review-tile"
          checked={session.choices.tile === size}
          onchange={() => void session.change({ tile: size })}
        />
        {label()}
      </label>{/each}
  </fieldset>
  <label class="option">
    <input
      type="checkbox"
      checked={session.choices.tilted}
      onchange={(event) => void session.change({ tilted: event.currentTarget.checked })}
    />
    {m.review_tilted()}
  </label>
  {#snippet footer()}
    <Button
      label={m.review_covers_reset()}
      disabled={session.choices.covers === null}
      onclick={() => void session.change({ covers: null })}
    />
    <Button variant="primary" label={m.review_done()} onclick={() => sheet.close()} />
  {/snippet}
</Sheet>

<style>
  .preview {
    width: min(12rem, 55%);
    margin: 0 auto 0.75rem;
  }
  .help {
    color: var(--text-secondary);
    font-size: 0.9rem;
  }
  .covers {
    list-style: none;
    padding: 0;
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(3.75rem, 1fr));
    gap: 0.6rem;
    margin-block: 0.75rem;
  }
  li {
    position: relative;
  }
  img {
    display: block;
    width: 100%;
    aspect-ratio: 100 / 158;
    object-fit: cover;
    border-radius: var(--radius-sm);
    background: var(--bg-surface-raised);
  }
  .remove {
    position: absolute;
    top: -0.5rem;
    inset-inline-end: -0.4rem;
    width: var(--hit-target);
    height: var(--hit-target);
    display: grid;
    place-items: start end;
  }
  .remove span {
    display: grid;
    place-items: center;
    width: 1.5rem;
    height: 1.5rem;
    border-radius: 999px;
    background: var(--text-primary);
    color: var(--bg-surface);
  }
  .remove:disabled {
    opacity: 0.35;
  }
  .add {
    width: 100%;
    height: 100%;
    min-height: 5.5rem;
    display: grid;
    place-items: center;
    align-content: center;
    gap: 0.3rem;
    border: 2px dashed var(--border-subtle);
    border-radius: var(--radius-sm);
    color: var(--text-secondary);
    font-size: var(--font-size-min);
    font-weight: 600;
  }
  .pick {
    width: 100%;
  }
  .search {
    width: 100%;
    min-height: var(--hit-target);
    padding: 0.5rem 0.7rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
    background: var(--bg-surface);
    color: var(--text-primary);
  }
  fieldset {
    display: flex;
    flex-wrap: wrap;
    gap: 0.25rem 1rem;
    margin-top: 0.5rem;
  }
  legend {
    font-weight: 600;
  }
  fieldset label,
  .option {
    display: flex;
    align-items: center;
    gap: 0.6rem;
    min-height: var(--hit-target);
  }
  input[type="checkbox"],
  input[type="radio"] {
    flex: none;
    width: 1.25rem;
    height: 1.25rem;
    accent-color: var(--accent-kit);
  }
</style>
