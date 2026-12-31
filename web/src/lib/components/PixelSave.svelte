<script lang="ts">
  // Saving a Pixel Lab icon: a local name, Save to your uploads (or the icon already
  // there), and Download PNG for serving it yourself as a web icon. Yoto has no way to remove
  // an uploaded icon, and the page says so before the first save. A moving icon saves and
  // downloads as its GIF; whether players animate it is not yet known.
  import { m } from "../paraglide/messages.js";
  import type { BuilderSavedIcon } from "../api/types.gen";
  import { BuilderError } from "../builder";
  import { errorLabel } from "../builder-labels";
  import type { PixelEditor } from "../pixel-editor";
  import { downloadGif, saveGif } from "../pixel-gif";
  import { downloadPng, saveIcon, tidyName } from "../pixel-lab";
  import Button from "./Button.svelte";
  import Notice from "./Notice.svelte";

  let {
    editor,
    version,
    name = $bindable(),
    saveLabel,
    onsaved,
  }: {
    editor: PixelEditor;
    version: number;
    name: string;
    saveLabel?: string | undefined;
    onsaved?: (icon: BuilderSavedIcon) => void;
  } = $props();
  let saving = $state(false),
    saved = $state<BuilderSavedIcon | null>(null),
    failed = $state("");
  const id = $props.id();
  const moving = $derived.by(() => {
    void version;
    return editor.moving;
  });
  const blank = $derived.by(() => {
    void version;
    return !editor.moving && editor.blank;
  });
  const tidy = $derived(tidyName(name));

  $effect(() => {
    void version;
    if (editor.dirty) saved = null;
  });

  async function save() {
    if (tidy === undefined || blank) return;
    saving = true;
    failed = "";
    saved = null;
    try {
      const icon = moving ? await saveGif(moving.gif, tidy) : await saveIcon(editor.pixels(), tidy);
      saved = icon;
      editor.saved();
      onsaved?.(icon);
    } catch (e) {
      failed = e instanceof BuilderError ? e.code : "request_failed";
    } finally {
      saving = false;
    }
  }
</script>

<div class="save">
  <label for={id + "-name"}>{m.pixel_name()}</label>
  <input
    id={id + "-name"}
    type="text"
    bind:value={name}
    maxlength="80"
    autocomplete="off"
    aria-invalid={tidy === undefined}
    aria-describedby={id + "-name-hint"}
  />
  <p id={id + "-name-hint"} class="hint">
    {tidy === undefined ? m.pixel_name_too_long() : m.pixel_name_hint()}
  </p>
  <p class="hint">{m.pixel_save_permanent()}</p>
  {#if moving}<p class="hint">{m.pixel_moving_untested()}</p>{/if}
  <div class="actions">
    <Button
      variant="primary"
      icon="check"
      label={saveLabel ?? m.pixel_save()}
      pending={saving}
      disabled={blank || tidy === undefined}
      onclick={() => void save()}
    />
    {#if moving}<Button
        icon="download"
        label={m.pixel_download_gif()}
        onclick={() => moving && downloadGif(moving.gif, tidy ?? "")}
      />
    {:else}<Button
        icon="download"
        label={m.pixel_download()}
        disabled={blank}
        onclick={() => downloadPng(editor.pixels(), tidy ?? "")}
      />{/if}
  </div>
  {#if blank}<p class="hint">{m.pixel_blank()}</p>{/if}
  {#if saved}<Notice tone="ok">
      {saved.reused ? m.pixel_saved_reused() : m.pixel_saved()}
    </Notice>{/if}
  {#if failed}<Notice tone="error">
      {failed === "request_failed" ? m.builder_load_failed() : errorLabel(failed)}
    </Notice>{/if}
</div>

<style>
  .save {
    display: grid;
    gap: 0.4rem;
  }
  label {
    font-weight: 600;
  }
  input {
    min-height: var(--hit-target);
    width: 100%;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
    background: var(--bg-surface);
    color: var(--text-primary);
    padding: 0.4rem 0.6rem;
    font-size: 1rem;
  }
  input[aria-invalid="true"] {
    border-color: var(--status-error);
  }
  .hint {
    color: var(--text-secondary);
    font-size: 0.85rem;
  }
  .actions {
    display: flex;
    flex-wrap: wrap;
    gap: 0.5rem;
    margin-top: 0.3rem;
  }
</style>
