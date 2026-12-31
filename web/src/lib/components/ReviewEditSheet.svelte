<script lang="ts">
  // What the pictures say: the name on the first one, a line of the parent's own, and which
  // figures show. No child's name appears unless a parent types it.
  import { m } from "../paraglide/messages.js";
  import { figureLabels } from "../review/labels";
  import { FIGURES, type Figure } from "../review/scene";
  import type { ReviewSession } from "../review/session.svelte";
  import Button from "./Button.svelte";
  import Sheet from "./Sheet.svelte";

  let { session, onclose }: { session: ReviewSession; onclose: () => void } = $props();
  let sheet: Sheet;
  // The fields start from the session and then follow the typing, spaces included.
  const start = () => ({ label: session.choices.label, note: session.choices.note });
  const { label, note } = start();

  function show(figure: Figure, on: boolean) {
    const hidden = session.choices.hidden.filter((other) => other !== figure);
    void session.change({ hidden: on ? hidden : [...hidden, figure] });
  }
</script>

<Sheet bind:this={sheet} title={m.review_edit_title()} {onclose}>
  <label class="field">
    {m.review_label()}<input
      type="text"
      maxlength="40"
      value={label}
      oninput={(event) => void session.change({ label: event.currentTarget.value.trim() })}
    /><small>{m.review_label_help()}</small>
  </label>
  <label class="field">
    {m.review_note()}<input
      type="text"
      maxlength="80"
      value={note}
      oninput={(event) => void session.change({ note: event.currentTarget.value.trim() })}
    /><small>{m.review_note_help()}</small>
  </label>
  <label class="option">
    <input
      type="checkbox"
      checked={session.choices.titles}
      onchange={(event) => void session.change({ titles: event.currentTarget.checked })}
    /><span>{m.review_titles()}<small>{m.review_titles_help()}</small></span>
  </label>
  <fieldset>
    <legend>{m.review_figures()}</legend>
    {#each FIGURES as figure (figure)}<label class="option">
        <input
          type="checkbox"
          checked={!session.choices.hidden.includes(figure)}
          onchange={(event) => show(figure, event.currentTarget.checked)}
        />
        {figureLabels[figure]()}
      </label>{/each}
  </fieldset>
  {#snippet footer()}<Button
      variant="primary"
      label={m.review_done()}
      onclick={() => sheet.close()}
    />{/snippet}
</Sheet>

<style>
  .field {
    display: grid;
    gap: 0.35rem;
    margin-bottom: 0.9rem;
    font-weight: 600;
  }
  .field input {
    min-height: var(--hit-target);
    padding: 0.5rem 0.7rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
    background: var(--bg-surface);
    color: var(--text-primary);
    font-weight: 400;
  }
  small {
    display: block;
    color: var(--text-secondary);
    font-size: 0.85rem;
    font-weight: 400;
  }
  .option {
    display: flex;
    align-items: center;
    gap: 0.6rem;
    min-height: var(--hit-target);
  }
  .option input {
    flex: none;
    width: 1.25rem;
    height: 1.25rem;
    accent-color: var(--accent-kit);
  }
  fieldset {
    margin-top: 0.75rem;
  }
  legend {
    font-weight: 600;
  }
</style>
