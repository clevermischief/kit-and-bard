<script lang="ts">
  // Any colour for Pixel Lab: a saturation/brightness square, a hue strip and a hex field,
  // with the current and new colours shown on the player's black screen. The choice is a draft
  // until Use colour, so dragging through shades never fills Recent colours.
  import { onMount } from "svelte";
  import { m } from "../paraglide/messages.js";
  import { hexToHsv, hsvToHex, readHex, type Hsv } from "../pixel-colour";
  import Button from "./Button.svelte";
  import PixelColourArea from "./PixelColourArea.svelte";

  let {
    start,
    onuse,
    oncancel,
  }: { start: string; onuse: (hex: string) => void; oncancel: () => void } = $props();
  const id = $props.id();
  // svelte-ignore state_referenced_locally (the picker opens on one colour and keeps its own draft)
  let colour = $state<Hsv>(hexToHsv(start) ?? { h: 0, s: 0, v: 0 });
  // svelte-ignore state_referenced_locally (initial hex input mirrors the picker's starting colour)
  let text = $state(hsvToHex(colour));
  const hex = $derived(hsvToHex(colour));
  const valid = $derived(readHex(text) !== undefined);
  const current = $derived(start.slice(0, 7));
  let panel = $state<HTMLDivElement>();

  // On a phone the picker opens below the fold; bring it into view without moving focus.
  onMount(() => panel?.scrollIntoView({ block: "nearest" }));

  function moved(next: Hsv) {
    colour = next;
    text = hsvToHex(next);
  }

  function typed(value: string) {
    text = value;
    const read = readHex(value);
    const next = read ? hexToHsv(read, colour.h) : undefined;
    if (next) colour = next;
  }

  function key(event: KeyboardEvent) {
    if (event.key !== "Escape") return;
    event.preventDefault();
    oncancel();
  }
</script>

<!-- svelte-ignore a11y_no_noninteractive_element_interactions (Escape from the square, strip or hex field closes the picker) -->
<div
  class="colour-picker"
  bind:this={panel}
  role="group"
  aria-label={m.pixel_picker_title()}
  onkeydown={key}
>
  <div class="areas">
    <PixelColourArea axis="plane" {colour} onchange={moved} />
    <PixelColourArea axis="hue" {colour} onchange={moved} />
  </div>
  <div class="details">
    <label class="field" for="{id}-hex">{m.pixel_picker_hex()}</label>
    <input
      id="{id}-hex"
      class="hex"
      value={text}
      spellcheck="false"
      autocomplete="off"
      maxlength="7"
      aria-invalid={!valid}
      aria-describedby={valid ? undefined : `${id}-hint`}
      oninput={(e) => typed(e.currentTarget.value)}
      onkeydown={(e) => {
        if (e.key === "Enter" && valid) {
          e.preventDefault();
          onuse(hex);
        }
      }}
    />
    {#if !valid}<p id="{id}-hint" class="hint">{m.pixel_picker_hex_hint()}</p>{/if}
    <div class="screen" role="img" aria-label={m.pixel_picker_compare({ current, hex })}>
      <span class="swatch" style={`background:${current}`}></span>
      <span class="swatch" style={`background:${hex}`}></span>
    </div>
    <p class="caption" aria-hidden="true">
      <span>{m.pixel_picker_current()}</span><span>{m.pixel_picker_new()}</span>
    </p>
    <div class="actions">
      <Button variant="primary" label={m.pixel_picker_use()} onclick={() => onuse(hex)} />
      <Button variant="quiet" label={m.pixel_picker_cancel()} onclick={oncancel} />
    </div>
  </div>
</div>

<style>
  .colour-picker {
    display: grid;
    gap: 1rem;
    padding: 0.9rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
    background: var(--bg-surface);
    scroll-margin: 5rem 0 calc(var(--bottom-nav-height) + env(safe-area-inset-bottom) + 0.75rem);
  }
  .areas {
    display: grid;
    gap: 0.75rem;
  }
  .details {
    display: grid;
    gap: 0.45rem;
    align-content: start;
  }
  .field {
    font-size: 0.85rem;
    font-weight: 600;
  }
  .hex {
    width: 8rem;
    padding: 0.45rem 0.6rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-sm);
    background: var(--bg-page);
    color: var(--text-primary);
    font-family: ui-monospace, monospace;
    font-size: 1rem;
  }
  .hex[aria-invalid="true"] {
    border-color: var(--status-error);
  }
  .hint {
    margin: 0;
    color: var(--text-secondary);
    font-size: 0.85rem;
  }
  .screen {
    display: flex;
    gap: 0.5rem;
    width: fit-content;
    padding: 0.5rem;
    border-radius: var(--radius-md);
    background: var(--icon-screen);
  }
  .swatch {
    width: 3rem;
    height: 3rem;
    border-radius: var(--radius-sm);
    box-shadow: inset 0 0 0 1px var(--icon-screen-edge);
  }
  .caption {
    display: flex;
    gap: 0.5rem;
    margin: 0;
    padding-inline: 0.5rem;
    color: var(--text-secondary);
    font-size: 0.8rem;
  }
  .caption span {
    width: 3rem;
    text-align: center;
  }
  .actions {
    display: flex;
    flex-wrap: wrap;
    gap: 0.5rem;
    margin-top: 0.3rem;
  }
  @media (min-width: 30rem) {
    .colour-picker {
      grid-template-columns: minmax(0, 16rem) auto;
    }
  }
</style>
