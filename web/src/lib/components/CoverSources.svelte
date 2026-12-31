<script lang="ts">
  // Where a cover's picture comes from: paste, a photo or file, a web address, or Your
  // files. Pasting anywhere on the page and dropping a picture work too.
  import type { StudioMediaItem, TitleCover } from "../api/types.gen";
  import { canReadClipboard, clipboardPicture } from "../clipboard-picture";
  import { m } from "../paraglide/messages.js";
  import { PICTURE_ACCEPT, picturesFrom } from "../pixel-picture";
  import { openMedia } from "../studio-media";
  import Button from "./Button.svelte";
  import Notice from "./Notice.svelte";
  import StudioFiles from "./StudioFiles.svelte";

  // onpick's second value is false for a picture already kept somewhere here. several
  // allows more than one at a time; titles are the covers of connected titles on the card.
  let {
    busy,
    several,
    titles,
    onpick,
  }: {
    busy: boolean;
    several: boolean;
    titles: readonly TitleCover[];
    onpick: (given: (Blob | string)[], keep: boolean) => void;
  } = $props();
  let input = $state<HTMLInputElement>(),
    address = $state(""),
    error = $state(""),
    over = $state(false),
    files = $state(false);
  const id = $props.id(),
    button = canReadClipboard();

  function pick(given: (Blob | string)[], keep = true) {
    error = "";
    onpick(several ? given : given.slice(0, 1), keep);
  }

  function chosen() {
    const given = [...(input?.files ?? [])];
    if (input) input.value = "";
    if (given.length) pick(given);
  }

  async function paste() {
    error = "";
    try {
      const given = await clipboardPicture();
      if (given) pick([given]);
      else error = m.cover_editor_paste_none();
    } catch {
      error = m.cover_editor_paste_refused();
    } // the parent said no, or the browser did
  }

  // pasted takes a picture, or a lone web address, pasted anywhere but into a text field.
  function pasted(event: ClipboardEvent) {
    const given = picturesFrom(event.clipboardData),
      field = event.target instanceof HTMLElement && event.target.isContentEditable;
    if (!given.length) {
      if (field) {
        event.preventDefault();
        error = m.cover_editor_paste_none();
      }
      return;
    }
    if (typeof given[0] === "string" && event.target instanceof HTMLInputElement) return;
    event.preventDefault();
    pick(given);
  }

  function dropped(event: DragEvent) {
    event.preventDefault();
    over = false;
    const given = picturesFrom(event.dataTransfer);
    if (given.length) pick(given);
  }

  async function fromFiles(item: StudioMediaItem) {
    try {
      pick([await openMedia(item)], false);
    } catch {
      error = m.pixel_picture_unreadable();
    }
  }

  // fromTitles takes the covers of connected titles, which this server passes on.
  async function fromTitles(chosen: readonly TitleCover[]) {
    const read = await Promise.allSettled(
      chosen.map(async (title) => {
        const response = await fetch(title.image, { credentials: "same-origin" });
        if (!response.ok) throw new Error("request_failed");
        return response.blob();
      }),
    );
    const given = read.flatMap((r) => (r.status === "fulfilled" ? [r.value] : []));
    if (given.length) pick(given);
    else error = m.cover_titles_failed();
  }
</script>

<svelte:window onpaste={pasted} />

<div
  class="sources"
  class:over
  role="group"
  aria-label={m.pixel_picture_drop_label()}
  ondragover={(e) => {
    e.preventDefault();
    over = true;
  }}
  ondragleave={() => (over = false)}
  ondrop={dropped}
>
  {#if error}<Notice tone="error">{error}</Notice>{/if}
  {#if titles.length}
    <div class="field" role="group" aria-labelledby={id + "-titles"}>
      <span id={id + "-titles"}>{m.cover_titles()}</span>
      <div class="titles">
        {#each titles as title (title.image)}
          <button
            type="button"
            class="title"
            disabled={busy}
            onclick={() => void fromTitles([title])}
          >
            <img src={title.image} alt="" loading="lazy" /><span>{title.title}</span>
          </button>
        {/each}
      </div>
      {#if several && titles.length > 1}<Button
          wide
          icon="grid"
          label={m.cover_titles_all()}
          disabled={busy}
          onclick={() => void fromTitles(titles)}
        />{/if}
    </div>
  {/if}
  <div class="ways">
    <Button
      variant="primary"
      wide
      icon="camera"
      label={several ? m.cover_editor_choose_several() : m.cover_editor_choose()}
      pending={busy}
      onclick={() => input?.click()}
    />
    <input
      bind:this={input}
      class="file"
      type="file"
      multiple={several}
      accept={PICTURE_ACCEPT}
      tabindex="-1"
      aria-hidden="true"
      onchange={chosen}
    />
    {#if button}<Button
        wide
        icon="download"
        label={m.cover_editor_paste()}
        disabled={busy}
        onclick={() => void paste()}
      />{/if}
    <Button
      wide
      icon="library"
      label={m.builder_cover_from_files()}
      disabled={busy}
      onclick={() => (files = true)}
    />
  </div>
  {#if !button}
    <div class="field">
      <span id={id + "-paste"}>{m.cover_editor_paste_here()}</span>
      <!-- Typing has nothing to say here: only a paste is taken. -->
      <div
        class="paste"
        contenteditable="true"
        role="textbox"
        tabindex="0"
        aria-labelledby={id + "-paste"}
        aria-describedby={id + "-paste-help"}
        onbeforeinput={(e) => {
          if (e.inputType !== "insertFromPaste") e.preventDefault();
        }}
      ></div>
      <p id={id + "-paste-help"} class="hint">{m.cover_editor_paste_here_help()}</p>
    </div>
  {/if}
  <form
    class="field"
    onsubmit={(e) => {
      e.preventDefault();
      if (address.trim()) pick([address.trim()]);
    }}
  >
    <label for={id + "-address"}>{m.pixel_picture_address()}</label>
    <div class="row">
      <input
        id={id + "-address"}
        type="url"
        inputmode="url"
        autocomplete="off"
        placeholder="https://"
        bind:value={address}
      />
      <Button
        type="submit"
        label={m.pixel_picture_fetch()}
        pending={busy}
        disabled={!address.trim()}
      />
    </div>
    <p class="hint">{m.cover_editor_address_help()}</p>
  </form>
  <p class="hint">{m.cover_editor_kinds()}</p>
</div>
{#if files}<StudioFiles
    mode="picture"
    onpick={(item) => void fromFiles(item)}
    onclose={() => (files = false)}
  />{/if}

<style>
  .sources {
    display: grid;
    gap: 1.1rem;
    width: min(100%, 28rem);
    margin-inline: auto;
    padding: 0.25rem;
    border: 2px dashed transparent;
    border-radius: var(--radius-md);
  }
  .over {
    border-color: var(--accent-kit);
    background: color-mix(in srgb, var(--accent-kit) 8%, var(--bg-surface));
  }
  .ways {
    display: grid;
    gap: 0.6rem;
  }
  .titles {
    display: flex;
    gap: 0.5rem;
    overflow-x: auto;
    padding: 4px;
  }
  .title {
    flex: none;
    display: grid;
    gap: 0.2rem;
    align-content: start;
    width: 5.5rem;
    padding: 0.3rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
    background: var(--bg-surface);
    color: var(--text-primary);
    cursor: pointer;
  }
  .title img {
    width: 100%;
    aspect-ratio: 1;
    object-fit: cover;
    border-radius: var(--radius-sm);
  }
  .field .title span {
    overflow: hidden;
    display: -webkit-box;
    -webkit-box-orient: vertical;
    line-clamp: 2;
    -webkit-line-clamp: 2;
    font-size: 0.75rem;
    font-weight: 400;
  }
  .file {
    position: absolute;
    width: 1px;
    height: 1px;
    opacity: 0;
    pointer-events: none;
  }
  .field {
    display: grid;
    gap: 0.35rem;
  }
  .field label,
  .field span {
    font-weight: 600;
    font-size: 0.9rem;
  }
  .row {
    display: flex;
    gap: 0.5rem;
  }
  .row input,
  .paste {
    flex: 1;
    min-width: 0;
    min-height: var(--hit-target);
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
    background: var(--bg-surface);
    color: var(--text-primary);
    padding: 0.4rem 0.6rem;
    font-size: 1rem;
  }
  .hint {
    color: var(--text-secondary);
    font-size: 0.85rem;
  }
</style>
