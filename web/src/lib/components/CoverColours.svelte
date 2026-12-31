<script lang="ts">
  // A row of colours from the cover's pictures, with white, black and the browser's own picker.
  import { PLAIN } from "../cover-draw";
  import { m } from "../paraglide/messages.js";

  let {
    colours: offered,
    label,
    value,
    onchoose,
  }: {
    colours: readonly string[];
    label: string;
    value: string;
    onchoose: (colour: string) => void;
  } = $props();
  const colours = $derived([...new Set([...offered, ...PLAIN])]);
</script>

<div class="row" role="group" aria-label={label}>
  {#each colours as colour (colour)}
    <button
      type="button"
      class="swatch"
      style={`background:${colour}`}
      aria-pressed={value === colour}
      aria-label={m.cover_editor_colour_named({ colour })}
      onclick={() => onchoose(colour)}
    ></button>
  {/each}
  <label class="own">
    {m.cover_editor_other_colour()}<input
      type="color"
      {value}
      onchange={(e) => onchoose(e.currentTarget.value)}
    />
  </label>
</div>

<style>
  .row {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.5rem;
  }
  .swatch {
    width: var(--hit-target);
    height: var(--hit-target);
    border: 2px solid var(--border-subtle);
    border-radius: 999px;
  }
  .swatch[aria-pressed="true"] {
    outline: 3px solid var(--accent-kit);
    outline-offset: 2px;
  }
  .own {
    display: flex;
    align-items: center;
    gap: 0.4rem;
    min-height: var(--hit-target);
    font-size: 0.9rem;
  }
  .own input {
    width: 3rem;
    height: 2.2rem;
    padding: 0.1rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-sm);
    background: var(--bg-surface);
  }
</style>
