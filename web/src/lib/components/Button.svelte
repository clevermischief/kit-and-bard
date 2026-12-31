<script lang="ts">
  import Icon, { type IconName } from "./Icon.svelte";

  type Variant = "primary" | "secondary" | "quiet" | "danger";
  let {
    label,
    onclick,
    variant = "secondary",
    icon,
    iconOnly = false,
    pending = false,
    disabled = false,
    type = "button",
    wide = false,
    pressed,
  }: {
    label: string;
    onclick?: (event: MouseEvent) => void;
    variant?: Variant;
    icon?: IconName;
    iconOnly?: boolean;
    pending?: boolean;
    disabled?: boolean;
    type?: "button" | "submit";
    wide?: boolean;
    pressed?: boolean;
  } = $props();
</script>

<!-- pending keeps the button's size and shows a spinner, so a slow player never looks like a dead tap. -->
<button
  {type}
  class="kb-button {variant}"
  class:icon-only={iconOnly}
  class:wide
  class:pending
  disabled={disabled || pending}
  aria-label={iconOnly ? label : undefined}
  title={iconOnly ? label : undefined}
  aria-busy={pending || undefined}
  aria-pressed={pressed}
  {onclick}
>
  {#if pending}<span class="spinner" aria-hidden="true"></span>{:else if icon}<Icon
      name={icon}
    />{/if}
  {#if !iconOnly}<span>{label}</span>{/if}
</button>

<style>
  .kb-button {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    gap: 0.45rem;
    min-height: var(--hit-target);
    padding: 0.5rem 1rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
    background: var(--bg-surface);
    color: var(--text-primary);
    font-size: 0.9rem;
    font-weight: 600;
    line-height: 1.2;
    text-align: center;
  }
  .primary {
    background: var(--accent-kit);
    border-color: var(--accent-kit);
    color: var(--text-on-accent);
  }
  .quiet {
    background: transparent;
    border-color: transparent;
    color: var(--text-secondary);
  }
  .danger {
    color: var(--status-error);
    border-color: color-mix(in srgb, var(--status-error) 45%, var(--border-subtle));
  }
  .secondary[aria-pressed="true"],
  .quiet[aria-pressed="true"] {
    border-color: var(--accent-kit);
    background: color-mix(in srgb, var(--accent-kit) 14%, var(--bg-surface));
    color: var(--text-primary);
    box-shadow: inset 0 0 0 1px var(--accent-kit);
  }
  .icon-only {
    min-width: var(--hit-target);
    padding: 0.5rem;
    border-radius: 999px;
  }
  .wide {
    width: 100%;
  }
  .kb-button:disabled:not(.pending) {
    opacity: 0.5;
  }
  .spinner {
    width: 1.1em;
    height: 1.1em;
    border: 2px solid currentColor;
    border-inline-end-color: transparent;
    border-radius: 50%;
    animation: spin 0.8s linear infinite;
  }
  @keyframes spin {
    to {
      transform: rotate(1turn);
    }
  }
</style>
