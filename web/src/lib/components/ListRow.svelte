<script lang="ts">
  // A tappable row that opens another page: icon, title, one line of help and a chevron, with an
  // optional short state on the right. Settings' list and its links use it.
  import Icon, { type IconName } from "./Icon.svelte";

  let {
    icon,
    title,
    help = "",
    badge = "",
    tone = "neutral",
    onclick,
  }: {
    icon: IconName;
    title: string;
    help?: string;
    badge?: string;
    tone?: "neutral" | "ok" | "warn";
    onclick: () => void;
  } = $props();
</script>

<button type="button" class="list-row" {onclick}>
  <span class="mark"><Icon name={icon} size="1.35rem" /></span>
  <span class="copy">
    <strong>{title}</strong>{#if help}<small>{help}</small>{/if}
  </span>
  {#if badge}<span class="badge {tone}">{badge}</span>{/if}
  <span class="go"><Icon name="chevron" /></span>
</button>

<style>
  .list-row {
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
    color: var(--text-secondary);
  }
  .mark {
    display: grid;
    place-items: center;
    flex: none;
    color: var(--accent-kit);
  }
  .copy {
    flex: 1;
    min-width: 0;
    display: grid;
    gap: 0.1rem;
  }
  strong {
    color: var(--text-primary);
    font-weight: 650;
  }
  small {
    font-size: 0.875rem;
  }
  strong,
  small {
    overflow-wrap: anywhere;
  }
  .badge {
    flex: none;
    padding: 0.1rem 0.55rem;
    border: 1px solid var(--border-subtle);
    border-radius: 999px;
    font-size: 0.8rem;
  }
  .badge.ok {
    border-color: var(--status-ok);
    color: var(--status-ok);
  }
  .badge.warn {
    border-color: var(--status-warn);
    color: var(--text-primary);
  }
  .go {
    display: grid;
    flex: none;
    transform: rotate(-90deg);
  }
</style>
