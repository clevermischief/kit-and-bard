<script lang="ts">
  import { SHELL_COLOURS, shellLabel, shellPaint } from "../player-colours";
  import { m } from "../paraglide/messages.js";
  let { value, onchange }: { value: string; onchange: (colour: string) => void } = $props();
  const name = $props.id();
</script>

<fieldset class="colour-picker">
  <legend>{m.shell_colour_heading()}</legend>
  <p>{m.shell_colour_help()}</p>
  <div class="palette">
    {#each SHELL_COLOURS as colour (colour)}
      <label class:selected={value === colour}>
        <input
          type="radio"
          {name}
          value={colour}
          checked={value === colour}
          onchange={() => onchange(colour)}
        />
        <span class="swatch" style={`--swatch:${shellPaint(colour)}`} aria-hidden="true">
          {value === colour ? "✓" : ""}
        </span>
        <span>{shellLabel(colour)}</span>
      </label>
    {/each}
  </div>
</fieldset>

<style>
  legend {
    font-size: 0.85rem;
    font-weight: 600;
  }
  p {
    font-size: 0.75rem;
    color: var(--text-secondary);
    margin-block: 0.4rem 0.7rem;
  }
  .palette {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(64px, 1fr));
    gap: 0.4rem;
  }
  /* .palette raises it above app.css's row layout for labels holding a radio. */
  .palette label {
    position: relative;
    display: grid;
    justify-items: center;
    align-content: center;
    gap: 0.3rem;
    padding: 0.4rem 0.2rem;
    min-height: 70px;
    border: 2px solid transparent;
    border-radius: var(--radius-md);
    font-size: var(--font-size-min);
    cursor: pointer;
  }
  label.selected {
    border-color: var(--accent-kit);
    background: var(--bg-surface-raised);
  }
  label:has(:focus-visible) {
    outline: 2px solid var(--focus-ring);
    outline-offset: 2px;
  }
  input {
    position: absolute;
    opacity: 0;
    width: 100%;
    height: 100%;
    inset: 0;
    cursor: pointer;
  }
  .swatch {
    display: grid;
    place-items: center;
    width: 30px;
    height: 30px;
    border-radius: 50%;
    background: var(--swatch);
    border: 1px solid var(--shell-outline);
    color: var(--player-screen);
    font-size: 1rem;
    font-weight: 700;
  }
  .selected .swatch {
    box-shadow: inset 0 0 0 4px var(--bg-surface);
  }
</style>
