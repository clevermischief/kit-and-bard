<script lang="ts">
  // The cover editor's tools: the pictures, what fills the card around them,
  // words and a series mark. Buttons and a slider do everything dragging does.
  import { TOOLS, type CoverEditorState, type Tool } from "../cover-editor.svelte";
  import { BACKGROUNDS, type BackgroundKind } from "../cover-design";
  import { BACKING, backgroundFor, coloursOf } from "../cover-draw";
  import { hidesCard } from "../cover-layers";
  import type { CoverWork } from "../cover-store";
  import { m } from "../paraglide/messages.js";
  import Button from "./Button.svelte";
  import CoverColours from "./CoverColours.svelte";
  import CoverPictureTool from "./CoverPictureTool.svelte";
  import CoverSeriesTool from "./CoverSeriesTool.svelte";
  import CoverWordsTool from "./CoverWordsTool.svelte";

  let {
    editor,
    work,
    title,
    onsource,
  }: {
    editor: CoverEditorState;
    work: CoverWork;
    title: string;
    onsource: (mode: "add" | "replace") => void;
  } = $props();
  const tool = $derived(editor.tool);
  const background = $derived(work.background),
    filled = $derived(hidesCard(work.layers)),
    colours = $derived(coloursOf(work.layers));
  const kinds = $derived(BACKGROUNDS.filter((kind) => backgroundFor(work.layers, kind) === kind)),
    drawn = $derived(backgroundFor(work.layers, background.kind));
  const TOOL_LABELS: Record<Tool, () => string> = {
    picture: m.cover_editor_pictures,
    background: m.cover_editor_background,
    words: m.cover_editor_words,
    series: m.cover_editor_series,
  };
  const KIND_LABELS: Record<BackgroundKind, () => string> = {
    blend: m.cover_editor_blend,
    mirror: m.cover_editor_mirror,
    soft: m.cover_editor_soft,
    colour: m.cover_editor_colour,
  };

  function choose(kind: BackgroundKind) {
    const first = background.colour === BACKING ? colours[0] : undefined; // the picture's own colour to begin with
    editor.background({ kind, colour: kind === "colour" && first ? first : background.colour });
  }
</script>

<div class="tools">
  <div class="bar">
    {#each TOOLS as one (one)}<Button
        label={TOOL_LABELS[one]()}
        pressed={tool === one}
        onclick={() => (editor.tool = one)}
      />{/each}
  </div>
  {#if tool === "picture"}<CoverPictureTool
      {editor}
      {work}
      {onsource}
    />{:else if tool === "background"}<section aria-label={m.cover_editor_background()}>
      {#if filled}<p class="hint">{m.cover_editor_filled()}</p>{:else}
        <div class="row">
          {#each kinds as kind (kind)}<Button
              label={KIND_LABELS[kind]()}
              pressed={drawn === kind}
              onclick={() => choose(kind)}
            />{/each}
        </div>
        {#if background.kind === "colour"}
          <CoverColours
            {colours}
            label={m.cover_editor_colours()}
            value={background.colour}
            onchoose={(colour) => editor.background({ kind: "colour", colour })}
          />
        {/if}
      {/if}
    </section>{:else if tool === "words"}<CoverWordsTool
      {editor}
      {work}
      {title}
    />{:else}<CoverSeriesTool {editor} {work} />{/if}
</div>

<style>
  .tools {
    display: grid;
    gap: 0.9rem;
    width: min(100%, 30rem);
    margin-inline: auto;
  }
  section {
    display: grid;
    gap: 0.6rem;
  }
  .bar {
    display: grid;
    grid-template-columns: repeat(4, auto);
    gap: 0.35rem;
    padding-bottom: 0.7rem;
    border-bottom: 1px solid var(--border-subtle);
  }
  .bar :global(button) {
    padding-inline: 0.4rem;
  }
  .row {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.5rem;
  }
  .hint {
    color: var(--text-secondary);
    font-size: 0.85rem;
  }
</style>
