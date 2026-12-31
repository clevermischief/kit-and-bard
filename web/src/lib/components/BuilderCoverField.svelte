<script lang="ts">
  // The draft's cover: a picture and a colour, each chosen or left random. A random
  // choice is drawn here, shown, and can be re-rolled within what was fixed, so the parent
  // sees the cover before the card is made. An edited card can also keep its current cover,
  // and any card can have a cover of the parent's own instead.
  import { onMount, untrack } from "svelte";
  import type { BuilderCover, BuilderKeptCover } from "../api/types.gen";
  import {
    coverColour,
    coverLabel,
    coverPicture,
    getCovers,
    isOwnCover,
    OWN,
    RANDOM,
    rollCover,
    startingChoice,
  } from "../builder-covers";
  import type { BuilderSession } from "../builder-session.svelte";
  import { m } from "../paraglide/messages.js";
  import Button from "./Button.svelte";
  import BuilderCoverPicker from "./BuilderCoverPicker.svelte";
  import { isKeptCover, keptCoverImage } from "../cover-store";
  import CoverEditor from "./CoverEditor.svelte";

  let { session, editing }: { session: BuilderSession; editing: boolean } = $props();
  let covers = $state<BuilderCover[]>([]);
  let failed = $state(false),
    open = $state(false),
    editor = $state<string>(); // editor: the kept cover being changed, "" for a new one
  // The choice as the parent left it; the draft holds the cover drawn from it.
  const start = untrack(() => startingChoice(session.cover, editing));
  let picture = $state(start.picture),
    colour = $state(start.colour);
  const pictures = $derived([...new Set(covers.map((cover) => cover.picture))]);
  const colours = $derived([...new Set(covers.map((cover) => cover.colour))]);
  const current = $derived(covers.find((cover) => cover.name === session.cover));
  const own = $derived(isOwnCover(session.cover));
  const rollable = $derived(
    picture !== "" && picture !== OWN && (picture === RANDOM || colour === RANDOM),
  );
  // cardCover is the cover an edited card has now, when it was made here and can be changed.
  const cardCover = $derived(
    editing && session.cover === "" ? (session.view?.card_cover ?? "") : "",
  );
  const shown = $derived(
    own ? session.details.image : keptCoverImage(cardCover) || (current?.image ?? ""),
  );
  // before is the Picture choice to go back to when the parent closes the editor unused.
  let before = start.picture;
  // mine is the own cover last on this card, to come back to after looking at a ready-made one.
  let mine: { cover: string; image: string } | undefined;
  const id = $props.id();

  function set(cover: string) {
    if (cover === session.cover) return;
    session.details.forget();
    session.cover = cover;
    session.changed();
  }
  function roll() {
    if (picture === OWN) {
      if (own) return;
      if (mine) {
        const { cover, image } = mine;
        set(cover);
        session.details.image = image;
      } else editor = "";
      return;
    }
    before = picture;
    set(rollCover(covers, picture, colour));
  }
  function made(cover: BuilderKeptCover) {
    picture = OWN;
    before = OWN;
    set(cover.cover);
    session.details.made(cover.image);
  }
  function editorClosed() {
    editor = undefined;
    if (!own) picture = before;
  }
  function choose(name: string) {
    open = false;
    [picture = RANDOM, colour = RANDOM] = name ? name.split("_") : [editing ? "" : RANDOM, RANDOM];
    if (name) set(name);
    else roll();
  }

  // change opens the editor on the cover the card has, when it was made here.
  function change() {
    editor = isKeptCover(session.cover) ? session.cover : cardCover;
  }

  // A connected title's cover arrives from outside this field: the Picture choice follows.
  $effect(() => {
    if (own) {
      picture = OWN;
      before = OWN;
      mine = { cover: session.cover, image: session.details.image };
    }
  });

  onMount(() => {
    getCovers().then(
      (list) => {
        covers = list.covers;
        // A new card shows a cover from the start; an older draft's random half is drawn now.
        if (!current && !session.details.busy && (session.cover !== "" || !editing)) roll();
      },
      () => {
        failed = true;
      },
    );
  });
</script>

<div class="field" role="group" aria-labelledby={id + "-label"}>
  <span id={id + "-label"}>{m.builder_cover()}</span>
  <div class="choices">
    <label>
      {m.builder_cover_picture()}
      <select bind:value={picture} disabled={covers.length === 0} onchange={roll}>
        {#if editing}<option value="">{m.builder_cover_keep_option()}</option>{/if}
        <option value={RANDOM}>{m.builder_cover_random_option()}</option>
        <option value={OWN}>{m.builder_cover_own_option()}</option>
        {#each pictures as name (name)}<option value={name}>{coverPicture(name)}</option>{/each}
      </select>
    </label>
    <label>
      {m.builder_cover_colour()}
      <select
        bind:value={colour}
        disabled={covers.length === 0 || picture === "" || picture === OWN}
        onchange={roll}
      >
        <option value={RANDOM}>{m.builder_cover_random_option()}</option>
        {#each colours as name (name)}<option value={name}>{coverColour(name)}</option>{/each}
      </select>
    </label>
  </div>
  <div class="row">
    {#if shown}<img src={shown} alt="" referrerpolicy="no-referrer" />{/if}
    <p class="hint">
      {own
        ? m.builder_cover_own_chosen()
        : session.cover
          ? m.builder_cover_chosen({ name: coverLabel(session.cover) })
          : editing
            ? m.builder_cover_keep()
            : m.builder_cover_random()}
    </p>
  </div>
  {#if session.details.busy}<p class="hint" role="status">{m.builder_cover_service_busy()}</p>{/if}
  {#if session.details.error}<p class="hint" role="alert">{session.details.error}</p>{/if}
  {#if failed}<p class="hint" role="alert">{m.builder_cover_failed()}</p>{/if}
  <div class="actions">
    {#if rollable}<Button
        variant="primary"
        icon="refresh"
        label={m.builder_cover_reroll()}
        onclick={roll}
      />{/if}
    <Button
      icon="studio"
      label={m.builder_cover_browse()}
      disabled={covers.length === 0}
      onclick={() => (open = true)}
    />
    <Button
      icon="camera"
      label={own || cardCover ? m.builder_cover_own_change() : m.builder_cover_own_make()}
      onclick={change}
    />
  </div>
</div>
{#if editor !== undefined}<CoverEditor
    cover={editor}
    title={session.title}
    titles={session.details.titles}
    onmade={made}
    onclose={editorClosed}
  />{/if}
{#if open}<BuilderCoverPicker
    {covers}
    chosen={session.cover}
    {editing}
    onchoose={choose}
    onclose={() => (open = false)}
  />{/if}

<style>
  .field {
    display: grid;
    gap: 0.5rem;
  }
  .field > span {
    font-size: 0.9rem;
    font-weight: 600;
  }
  .choices {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 0.6rem;
  }
  label {
    display: grid;
    gap: 0.3rem;
    font-size: 0.85rem;
    min-width: 0;
  }
  select {
    width: 100%;
    min-height: var(--hit-target);
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
    background: var(--bg-surface);
    color: var(--text-primary);
    padding: 0.5rem 0.75rem;
  }
  select:disabled {
    opacity: 0.5;
  }
  .row {
    display: flex;
    gap: 0.75rem;
    align-items: center;
  }
  img {
    width: 4rem;
    aspect-ratio: 250 / 396;
    object-fit: cover;
    border-radius: var(--radius-sm);
    filter: brightness(var(--art-brightness, 1));
  }
  .hint {
    color: var(--text-secondary);
    font-size: 0.85rem;
  }
  .actions {
    display: flex;
    flex-wrap: wrap;
    gap: 0.5rem;
  }
</style>
