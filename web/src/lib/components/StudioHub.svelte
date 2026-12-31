<script lang="ts">
  import { go } from "../navigation";
  // Studio's start page choices: make a card, change one made before, draw an icon, or
  // look through the icon library.
  // Big tiles a parent can read at a glance, in place of buttons squeezed beside the heading.
  import { m } from "../paraglide/messages.js";
  import type { IconName } from "./Icon.svelte";
  import Icon from "./Icon.svelte";

  let {
    onnew,
    onedit,
    onicons,
    onfiles,
    editing = false,
    part = "all",
  }: {
    onnew: () => void;
    onedit: () => void;
    onicons: () => void;
    onfiles: () => void;
    editing?: boolean;
    // With drafts to show, Make a card comes first, then the drafts, then the rest.
    part?: "all" | "first" | "rest";
  } = $props();
  const tiles: {
    id: string;
    icon: IconName;
    label: () => string;
    help: () => string;
    run: () => void;
    primary?: boolean;
  }[] = [
    {
      id: "new",
      icon: "plus",
      label: m.studio_hub_new,
      help: m.studio_hub_new_help,
      run: () => onnew(),
      primary: true,
    },
    {
      id: "edit",
      icon: "library",
      label: m.studio_hub_edit,
      help: m.studio_hub_edit_help,
      run: () => onedit(),
    },
    {
      id: "draw",
      icon: "pixel",
      label: m.studio_hub_draw,
      help: m.studio_hub_draw_help,
      run: () => {
        go("/studio/pixel");
      },
    },
    {
      id: "icons",
      icon: "grid",
      label: m.studio_hub_icons,
      help: m.studio_hub_icons_help,
      run: () => onicons(),
    },
    {
      id: "files",
      icon: "download",
      label: m.studio_hub_files,
      help: m.studio_hub_files_help,
      run: () => onfiles(),
    },
  ];
</script>

<ul class="hub">
  {#each tiles.filter((t) => part === "all" || (part === "first") === (t.primary === true)) as tile (tile.id)}
    <li>
      <button
        type="button"
        class:primary={tile.primary}
        aria-busy={tile.id === "edit" && editing}
        disabled={tile.id === "edit" && editing}
        onclick={tile.run}
      >
        <span class="mark"><Icon name={tile.icon} size="1.5rem" /></span>
        <span class="copy"><strong>{tile.label()}</strong><small>{tile.help()}</small></span>
      </button>
    </li>
  {/each}
</ul>

<style>
  .hub {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(100%, 15rem), 1fr));
    gap: var(--space-3);
    list-style: none;
    margin: 0;
    padding: 0;
  }
  button {
    display: flex;
    align-items: flex-start;
    gap: 0.85rem;
    width: 100%;
    height: 100%;
    min-height: var(--hit-target);
    padding: 1rem;
    text-align: start;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-lg);
    background: var(--bg-surface);
    color: var(--text-primary);
  }
  button:disabled {
    opacity: 0.6;
  }
  .primary {
    border-color: var(--accent-kit);
    box-shadow: inset 0 0 0 1px var(--accent-kit);
  }
  .mark {
    display: grid;
    place-items: center;
    flex: none;
    width: 2.75rem;
    height: 2.75rem;
    border-radius: var(--radius-md);
    background: var(--bg-surface-raised);
    color: var(--accent-kit);
  }
  .primary .mark {
    background: var(--accent-kit);
    color: var(--text-on-accent);
  }
  .copy {
    display: grid;
    gap: 0.15rem;
  }
  strong {
    font-family: var(--font-heading);
    font-size: 1.05rem;
    font-weight: 700;
  }
  small {
    color: var(--text-secondary);
    font-size: 0.875rem;
  }
</style>
