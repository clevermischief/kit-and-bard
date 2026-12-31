<script lang="ts">
  // Activity's tabs are links, so a parent can keep or share the one they are on.
  import type { ActivityView } from "../activity-route";
  import type { IconName } from "./Icon.svelte";
  import { m } from "../paraglide/messages.js";
  import Icon from "./Icon.svelte";

  let { view, href }: { view: ActivityView; href: (view: ActivityView) => string } = $props();
  const tabs: [ActivityView, IconName, () => string][] = [
    ["listening", "history", m.history_tab_listening],
    ["stats", "status", m.stats_tab],
    ["heard", "people", m.heard_tab],
    ["battery", "bolt", m.history_tab_battery],
  ];
</script>

<nav class="tabs" aria-label={m.nav_history()}>
  {#each tabs as [key, icon, label] (key)}
    <a
      href={href(key)}
      aria-current={view === key ? "page" : undefined}
      class:chosen={view === key}
    >
      <Icon name={icon} />{label()}
    </a>
  {/each}
</nav>

<style>
  .tabs {
    display: flex;
    gap: 0.25rem;
    margin-bottom: 1rem;
    border-bottom: 1px solid var(--border-subtle);
    overflow-x: auto;
    scrollbar-width: none;
  }
  a {
    flex: none;
    white-space: nowrap;
    display: inline-flex;
    align-items: center;
    gap: 0.4rem;
    min-height: var(--hit-target);
    padding: 0.4rem 0.8rem;
    margin-bottom: -1px;
    border-bottom: 3px solid transparent;
    color: var(--text-secondary);
    font-weight: 600;
    text-decoration: none;
  }
  .chosen {
    border-bottom-color: var(--accent-kit);
    color: var(--text-primary);
  }
  a:focus-visible {
    outline: 2px solid var(--accent-kit);
    outline-offset: -2px;
  }
  @media (max-width: 639px) {
    a {
      flex: 1;
      justify-content: center;
      padding-inline: 0.4rem;
      font-size: 0.9rem;
    }
    a :global(svg) {
      display: none;
    }
  }
</style>
