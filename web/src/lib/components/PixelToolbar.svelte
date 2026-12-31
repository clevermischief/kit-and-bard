<script lang="ts">
  // Pixel Lab's tools and colours. The swatches show icon colours, which are content,
  // so they are set from the palette data and never from the theme.
  import { m } from "../paraglide/messages.js";
  import type { PixelEditor } from "../pixel-editor";
  import { PALETTE } from "../pixel-palette";
  import { TOOLS, type Tool } from "../pixel-tools";
  import Button from "./Button.svelte";
  import PixelColourPicker from "./PixelColourPicker.svelte";
  import Icon, { type IconName } from "./Icon.svelte";

  let {
    editor,
    version,
    recent,
    grid = $bindable(),
  }: { editor: PixelEditor; version: number; recent: string[]; grid: boolean } = $props();
  const names: Record<Tool, () => string> = {
    pencil: m.pixel_tool_pencil,
    eraser: m.pixel_tool_eraser,
    fill: m.pixel_tool_fill,
    eyedropper: m.pixel_tool_eyedropper,
  };
  const icons: Record<Tool, IconName> = {
    pencil: "pencil",
    eraser: "eraser",
    fill: "fill",
    eyedropper: "eyedropper",
  };
  let picking = $state(false);
  let opener = $state<HTMLButtonElement>();
  const close = () => {
    picking = false;
    opener?.focus();
  };
  const shown = $derived.by(() => {
    void version;
    return {
      tool: editor.tool,
      hex: editor.hex.slice(0, 7),
      undo: editor.canUndo,
      redo: editor.canRedo,
    };
  });
</script>

<div class="toolbar">
  <div class="row" role="group" aria-label={m.pixel_tools()}>
    {#each TOOLS as tool (tool)}
      <Button
        icon={icons[tool]}
        label={names[tool]()}
        pressed={shown.tool === tool}
        variant={shown.tool === tool ? "primary" : "secondary"}
        onclick={() => editor.setTool(tool)}
      />
    {/each}
  </div>
  <div class="row">
    <Button
      icon="undo"
      iconOnly
      label={m.pixel_undo()}
      disabled={!shown.undo}
      onclick={() => editor.undo()}
    />
    <Button
      icon="redo"
      iconOnly
      label={m.pixel_redo()}
      disabled={!shown.redo}
      onclick={() => editor.redo()}
    />
    <Button
      icon="grid"
      iconOnly
      label={m.pixel_grid()}
      pressed={grid}
      onclick={() => (grid = !grid)}
    />
  </div>
  <div class="colours" role="group" aria-label={m.pixel_colours()}>
    {#each PALETTE as hex (hex)}
      <button
        type="button"
        class="swatch"
        class:chosen={shown.hex === hex && shown.tool !== "eraser"}
        style={`background:${hex}`}
        aria-label={m.pixel_colour({ hex })}
        aria-pressed={shown.hex === hex}
        onclick={() => editor.setColour(hex)}
      ></button>
    {/each}
    <button
      type="button"
      class="swatch custom"
      bind:this={opener}
      aria-label={m.pixel_colour_custom()}
      title={m.pixel_colour_custom()}
      aria-expanded={picking}
      onclick={() => (picking = !picking)}
    >
      <Icon name="plus" />
    </button>
  </div>
  {#if recent.length > 0}
    <div class="colours" role="group" aria-label={m.pixel_colours_recent()}>
      {#each recent as hex (hex)}
        <button
          type="button"
          class="swatch"
          class:chosen={shown.hex === hex.slice(0, 7)}
          style={`background:${hex}`}
          aria-label={m.pixel_colour({ hex })}
          aria-pressed={shown.hex === hex.slice(0, 7)}
          onclick={() => editor.setColour(hex)}
        ></button>
      {/each}
    </div>
  {/if}
  {#if picking}
    <PixelColourPicker
      start={editor.hex}
      onuse={(hex) => {
        editor.setColour(hex);
        close();
      }}
      oncancel={close}
    />
  {/if}
</div>

<style>
  .toolbar {
    display: grid;
    gap: 0.6rem;
  }
  .row,
  .colours {
    display: flex;
    flex-wrap: wrap;
    gap: 0.4rem;
  }
  .swatch {
    width: var(--hit-target);
    height: var(--hit-target);
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-sm);
  }
  .swatch.chosen {
    outline: 3px solid var(--accent-kit);
    outline-offset: 2px;
  }
  .custom {
    border-style: dashed;
    background: var(--bg-surface);
    color: var(--text-primary);
    display: grid;
    place-items: center;
  }
  .custom[aria-expanded="true"] {
    outline: 3px solid var(--accent-kit);
    outline-offset: 2px;
  }
</style>
