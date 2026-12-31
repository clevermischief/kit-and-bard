<script lang="ts">
  import type { PlayerView } from "../api/types.gen";
  import { m } from "../paraglide/messages.js";
  import ShortcutDrawer from "./ShortcutDrawer.svelte";
  import Icon from "./Icon.svelte";
  let { player, visiblePlayers }: { player: PlayerView; visiblePlayers: string[] } = $props();
  let open = $state(false);
  let opener: HTMLButtonElement;
</script>

<button
  class="quick-launch"
  bind:this={opener}
  onclick={() => (open = true)}
  aria-haspopup="dialog"
>
  <Icon name="music" /><span>{m.shortcut_open()}</span>
</button>
{#if open}<ShortcutDrawer
    {player}
    {visiblePlayers}
    onclose={() => {
      open = false;
      opener?.focus();
    }}
  />{/if}

<style>
  .quick-launch {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    gap: 0.5rem;
    width: 100%;
    min-height: var(--hit-target);
    border: 1px solid color-mix(in srgb, var(--accent-kit) 40%, var(--border-subtle));
    border-radius: var(--radius-md);
    background: color-mix(in srgb, var(--accent-kit) 10%, var(--bg-surface));
    padding: 0.5rem 0.75rem;
    color: var(--text-primary);
    font-size: 0.9rem;
    font-weight: 600;
  }
  .quick-launch :global(svg) {
    color: var(--accent-kit);
  }
</style>
