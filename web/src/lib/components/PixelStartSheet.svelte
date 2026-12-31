<script lang="ts">
  // Pixel Lab's one "New drawing" choice: blank, a copy of an icon, or a picture. Keeps
  // the page header to two buttons, so the board shows on a phone without scrolling.
  import { m } from "../paraglide/messages.js";
  import type { IconName } from "./Icon.svelte";
  import Icon from "./Icon.svelte";
  import Sheet from "./Sheet.svelte";

  type Start = "blank" | "icon" | "picture";
  let { onstart, onclose }: { onstart: (kind: Start) => void; onclose: () => void } = $props();
  let sheet = $state<Sheet>();
  let chosen: Start | null = null;
  const options: { kind: Start; icon: IconName; label: () => string; help: () => string }[] = [
    { kind: "blank", icon: "plus", label: m.pixel_new_blank, help: m.pixel_new_blank_help },
    { kind: "icon", icon: "pixel", label: m.pixel_from_icon, help: m.pixel_from_icon_help },
    {
      kind: "picture",
      icon: "sparkle",
      label: m.pixel_from_picture,
      help: m.pixel_from_picture_help,
    },
  ];
  // The choice runs once the sheet has closed, so a sheet it opens is not stacked on this one.
  function closed() {
    onclose();
    if (chosen) onstart(chosen);
  }
</script>

<Sheet bind:this={sheet} title={m.pixel_new()} onclose={closed}>
  <ul class="options">
    {#each options as option (option.kind)}
      <li>
        <button
          type="button"
          onclick={() => {
            chosen = option.kind;
            sheet?.close();
          }}
        >
          <Icon name={option.icon} size="1.4rem" />
          <span><strong>{option.label()}</strong><small>{option.help()}</small></span>
        </button>
      </li>
    {/each}
  </ul>
</Sheet>

<style>
  .options {
    display: grid;
    gap: var(--space-2);
    list-style: none;
    margin: 0;
    padding: 0;
  }
  button {
    display: flex;
    align-items: center;
    gap: 0.85rem;
    width: 100%;
    min-height: var(--hit-target);
    padding: 0.85rem 1rem;
    text-align: start;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
    background: var(--bg-surface);
    color: var(--accent-kit);
  }
  span {
    display: grid;
    gap: 0.1rem;
  }
  strong {
    color: var(--text-primary);
    font-weight: 650;
  }
  small {
    color: var(--text-secondary);
    font-size: 0.85rem;
  }
</style>
