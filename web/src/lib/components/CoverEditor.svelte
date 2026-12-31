<script lang="ts">
  // The cover editor: a full screen that starts with where the picture comes from, then
  // shows the card with its tools. Use this cover keeps it on this server; the card takes it to
  // Yoto when it is made or updated.
  import { onMount } from "svelte";
  import type { BuilderKeptCover, TitleCover } from "../api/types.gen";
  import { CoverEditorState } from "../cover-editor.svelte";
  import { m } from "../paraglide/messages.js";
  import Button from "./Button.svelte";
  import CoverCrop from "./CoverCrop.svelte";
  import CoverSources from "./CoverSources.svelte";
  import CoverStage from "./CoverStage.svelte";
  import CoverTools from "./CoverTools.svelte";
  import Notice from "./Notice.svelte";
  import Sheet from "./Sheet.svelte";

  // cover is one kept here to change, or "" to start a new one.
  // title is the card's, offered as words; titles are the covers of connected titles on it.
  let {
    cover,
    title,
    titles,
    onmade,
    onclose,
  }: {
    cover: string;
    title: string;
    titles: readonly TitleCover[];
    onmade: (cover: BuilderKeptCover) => void;
    onclose: () => void;
  } = $props();
  const editor = new CoverEditorState();
  let sheet = $state<Sheet>(),
    another = $state<"" | "add" | "replace">(""),
    opening = $state(false);

  onMount(() => {
    if (cover) {
      opening = true;
      void editor.open(cover).finally(() => (opening = false));
    }
    return () => editor.close();
  });

  async function pick(given: (Blob | string)[], keep: boolean) {
    if (await editor.take(given, keep, another === "replace")) {
      another = "";
      sheet?.scrollToTop();
    }
  }

  async function use() {
    const kept = await editor.save();
    if (kept) {
      onmade(kept);
      sheet?.close();
    }
  }
</script>

<Sheet bind:this={sheet} title={m.cover_editor_title()} size="page" {onclose}>
  <div class="editor">
    {#if editor.error}<Notice tone="error">{editor.error}</Notice>{/if}
    {#if opening}
      <p class="hint" role="status">{m.cover_editor_opening()}</p>
    {:else if !editor.work || another}
      {#if another}<div class="row">
          <Button icon="previous" label={m.cover_editor_back()} onclick={() => (another = "")} />
        </div>{/if}
      <CoverSources
        busy={editor.busy}
        {titles}
        several={another !== "replace"}
        onpick={(given, keep) => void pick(given, keep)}
      />
    {:else if editor.cropping}
      <CoverCrop {editor} layer={editor.layer} several={editor.work.layers.length > 1} />
    {:else}
      <CoverStage {editor} work={editor.work} />
      <CoverTools
        {editor}
        work={editor.work}
        {title}
        onsource={(mode) => {
          another = mode;
          sheet?.scrollToTop();
        }}
      />
      <p class="hint">{m.cover_editor_kept()}</p>
    {/if}
  </div>
  {#snippet footer()}
    {#if editor.cropping}<Button
        variant="primary"
        icon="check"
        label={m.cover_crop_done()}
        onclick={() => (editor.cropping = false)}
      />
    {:else}<Button label={m.builder_cancel()} onclick={() => sheet?.close()} />{/if}
    {#if editor.work && !another && !editor.cropping}<Button
        variant="primary"
        icon="check"
        label={m.cover_editor_use()}
        pending={editor.busy}
        onclick={() => void use()}
      />{/if}
  {/snippet}
</Sheet>

<style>
  .editor {
    --cover-height: clamp(13rem, 38dvh, 32rem);
    display: grid;
    gap: 0.9rem;
  }
  /* A control reached with the keyboard is not left under the card. */
  .editor :global(:is(button, input, select, textarea)) {
    scroll-margin-top: calc(var(--cover-height) + 1.5rem);
  }
  .row {
    display: flex;
    flex-wrap: wrap;
    justify-content: center;
    gap: 0.5rem;
  }
  .hint {
    color: var(--text-secondary);
    font-size: 0.85rem;
    text-align: center;
  }
</style>
