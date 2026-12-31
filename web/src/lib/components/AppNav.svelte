<script lang="ts">
  import { m } from "../paraglide/messages.js";
  import { navOwner, navTabs, type AppTab } from "../navigation";
  import Icon, { type IconName } from "./Icon.svelte";

  // Top tabs on wide screens; a fixed bottom bar within thumb reach on phones.
  // One bar for both products: Settings is the header's gear, so it is not here.
  let {
    tab,
    players,
    studio,
    accessible,
    onselect,
  }: {
    tab: AppTab;
    players: boolean;
    studio: boolean;
    accessible: boolean;
    onselect: (next: AppTab) => void;
  } = $props();

  const LABELS: Partial<Record<AppTab, { label: () => string; icon: IconName }>> = {
    players: { label: m.nav_players, icon: "speaker" },
    library: { label: m.nav_library, icon: "library" },
    routines: { label: m.nav_routines, icon: "routine" },
    activity: { label: m.nav_history, icon: "history" },
    studio: { label: m.nav_studio, icon: "studio" },
    pixel: { label: m.nav_pixel, icon: "pixel" },
  };
  const items = $derived(
    navTabs(players, studio).flatMap((t) => {
      const item = LABELS[t];
      return item ? [{ tab: t, ...item }] : [];
    }),
  );
  const owner = $derived(navOwner(tab, players, studio));
</script>

<nav class="app-nav" aria-label={m.app_navigation()}>
  {#each items as item (item.tab)}
    <button
      class:chosen={owner === item.tab}
      aria-current={owner === item.tab ? "page" : undefined}
      disabled={!accessible}
      onclick={() => onselect(item.tab)}
    >
      <Icon name={item.icon} size="1.35rem" /><span>{item.label()}</span>
    </button>
  {/each}
</nav>

<style>
  .app-nav {
    display: flex;
    gap: 0.25rem;
    margin-inline-end: auto;
  }
  button {
    display: inline-flex;
    align-items: center;
    gap: 0.45rem;
    padding: 0.5rem 0.9rem;
    border-radius: var(--radius-md);
    color: var(--text-secondary);
    font-size: 0.9rem;
    font-weight: 550;
  }
  button:disabled {
    opacity: 0.45;
  }
  .chosen {
    background: var(--bg-surface-raised);
    color: var(--text-primary);
    font-weight: 650;
    box-shadow: inset 0 -3px var(--accent-kit);
  }
  @media (max-width: 639px) {
    .app-nav {
      position: fixed;
      z-index: 20;
      inset-inline: 0;
      bottom: 0;
      margin: 0;
      gap: 0;
      padding: 0.25rem max(0.25rem, env(safe-area-inset-right)) env(safe-area-inset-bottom)
        max(0.25rem, env(safe-area-inset-left));
      min-height: calc(var(--bottom-nav-height) + env(safe-area-inset-bottom));
      border-top: 1px solid var(--border-subtle);
      background: var(--bg-surface);
      /* Its own layer, so Android Chrome does not repaint it mid-scroll (jitter) while the address bar moves. */
      transform: translateZ(0);
      backface-visibility: hidden;
    }
    /* Bar colour past the screen's bottom edge: while the address bar shows or hides, Chrome briefly
       places the bar a little high, and the page must not show through underneath. */
    .app-nav::after {
      content: "";
      position: absolute;
      inset-inline: 0;
      top: 100%;
      height: 100vh;
      background: var(--bg-surface);
      pointer-events: none;
    }
    button {
      flex: 1 1 0;
      min-width: 0;
      flex-direction: column;
      justify-content: center;
      gap: 0.15rem;
      padding: 0.35rem 0.1rem;
      border-radius: var(--radius-md);
      font-size: var(--font-size-min);
    }
    button span {
      max-width: 100%;
      overflow: hidden;
      text-overflow: ellipsis;
      white-space: nowrap;
    }
    .chosen {
      background: transparent;
      box-shadow: none;
      color: var(--accent-kit);
    }
    .chosen :global(svg) {
      padding: 0.15rem 0.9rem;
      box-sizing: content-box;
      border-radius: 999px;
      background: color-mix(in srgb, var(--accent-kit) 16%, transparent);
    }
  }
</style>
