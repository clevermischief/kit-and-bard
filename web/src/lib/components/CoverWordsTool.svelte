<script lang="ts">
  // Words on a cover: the card's title or any others, each with its letters, size, colour
  // and edge. They stay words, so they can be changed whenever the cover is opened again.
  import type { CoverEditorState } from "../cover-editor.svelte";
  import type { CoverWork } from "../cover-store";
  import {
    EFFECTS,
    FONTS,
    MAX_TEXT,
    MAX_TEXTS,
    TEXT_SIZES,
    newText,
    type CoverText,
    type Effect,
  } from "../cover-words";
  import { behindWords, coloursOf } from "../cover-draw";
  import { reach } from "../cover-layers";
  import { m } from "../paraglide/messages.js";
  import Button from "./Button.svelte";
  import CoverColours from "./CoverColours.svelte";
  import { fontLabel } from "../cover-labels";

  let { editor, work, title }: { editor: CoverEditorState; work: CoverWork; title: string } =
    $props();
  const id = $props.id();
  const text = $derived(editor.text),
    colours = $derived(coloursOf(work.layers));
  const EFFECT_LABELS: Record<Effect, () => string> = {
    none: m.cover_editor_effect_none,
    shadow: m.cover_editor_effect_shadow,
    outline: m.cover_editor_effect_outline,
  };
  const titled = $derived(
    title.trim() !== "" && !work.texts.some((t) => t.text.trim() === title.trim()),
  );

  function add(words: string) {
    editor.addText(
      newText(words, reach(work.layers), behindWords(work.layers, work.background), work.texts),
    );
  }
  // change is one undo step for a run of typing or sliding in the same field.
  function change(part: Partial<CoverText>, run = "") {
    if (!text) return;
    if (run) editor.once(run);
    else editor.step();
    editor.putText({ ...text, ...part });
  }
</script>

<section aria-label={m.cover_editor_words()}>
  <div class="row">
    {#if titled}<Button
        icon="plus"
        label={m.cover_editor_words_title()}
        disabled={work.texts.length >= MAX_TEXTS}
        onclick={() => add(title.trim())}
      />{/if}
    <Button
      icon="plus"
      label={m.cover_editor_words_add()}
      disabled={work.texts.length >= MAX_TEXTS}
      onclick={() => add(m.cover_editor_words_new())}
    />
  </div>
  {#if work.texts.length > 1}
    <div class="row" role="group" aria-label={m.cover_editor_words_which()}>
      {#each work.texts as one, i (i)}<Button
          label={one.text.trim().slice(0, 18) || "…"}
          pressed={editor.chosen === i}
          onclick={() => (editor.chosen = i)}
        />{/each}
    </div>
  {/if}
  {#if text}
    <label class="field">
      {m.cover_editor_words_text()}
      <textarea
        rows="2"
        maxlength={MAX_TEXT}
        value={text.text}
        oninput={(e) => change({ text: e.currentTarget.value }, "typing")}
        onchange={() => editor.settle()}></textarea>
    </label>
    <div class="pair">
      <label class="field">
        {m.cover_editor_letters()}
        <select
          value={text.font}
          onchange={(e) => {
            const font = FONTS.find((f) => f === e.currentTarget.value);
            if (font) change({ font });
          }}
        >
          {#each FONTS as font (font)}<option value={font}>{fontLabel(font)}</option>{/each}
        </select>
      </label>
      <label class="field" for={id + "-size"}>
        {m.cover_editor_size()}
        <input
          id={id + "-size"}
          type="range"
          min={TEXT_SIZES.least}
          max={TEXT_SIZES.most}
          step="0.005"
          value={text.size}
          aria-valuetext={m.cover_editor_size_value({ percent: Math.round(text.size * 100) })}
          oninput={(e) => change({ size: Number(e.currentTarget.value) }, "size")}
          onchange={() => editor.settle()}
        />
      </label>
    </div>
    <CoverColours
      {colours}
      label={m.cover_editor_words_colour()}
      value={text.colour}
      onchoose={(colour) => change({ colour })}
    />
    <div class="row" role="group" aria-label={m.cover_editor_effect()}>
      {#each EFFECTS as effect (effect)}<Button
          label={EFFECT_LABELS[effect]()}
          pressed={text.effect === effect}
          onclick={() => change({ effect })}
        />{/each}
      <Button
        variant="danger"
        label={m.cover_editor_words_remove()}
        onclick={() => editor.removeText()}
      />
    </div>
  {:else}<p class="hint">{m.cover_editor_words_none()}</p>{/if}
</section>

<style>
  section {
    display: grid;
    gap: 0.7rem;
  }
  .row {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.5rem;
  }
  .pair {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 0.75rem;
  }
  .field {
    display: grid;
    gap: 0.2rem;
    min-width: 0;
    font-size: 0.9rem;
  }
  textarea,
  select {
    width: 100%;
    min-height: var(--hit-target);
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
    background: var(--bg-surface);
    color: var(--text-primary);
    padding: 0.45rem 0.65rem;
    font-size: 1rem;
  }
  input {
    width: 100%;
    min-height: var(--hit-target);
    accent-color: var(--accent-kit);
  }
  .hint {
    color: var(--text-secondary);
    font-size: 0.85rem;
  }
</style>
