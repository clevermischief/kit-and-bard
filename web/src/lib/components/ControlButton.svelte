<script lang="ts">
  import { onDestroy, type Snippet } from "svelte";
  import Icon, { type IconName } from "./Icon.svelte";
  // Scroll-safe: a press that moves more than 8px is a scroll, not a tap.
  let {
    label,
    disabled = false,
    onactivate,
    icon,
    text = "",
    primary = false,
    pending = false,
    large = false,
    tile = false,
    children,
  }: {
    label: string;
    disabled?: boolean;
    onactivate: () => void;
    icon?: IconName;
    text?: string;
    primary?: boolean;
    pending?: boolean;
    large?: boolean;
    tile?: boolean;
    children?: Snippet;
  } = $props();
  let origin: { x: number; y: number } | null = null;
  let moved = false;
  let pressed = $state(false);
  let pressTimer: ReturnType<typeof setTimeout> | undefined;

  function pointerDown(event: PointerEvent) {
    origin = { x: event.clientX, y: event.clientY };
    moved = false;
  }

  function pointerMove(event: PointerEvent) {
    if (origin && Math.hypot(event.clientX - origin.x, event.clientY - origin.y) > 8) moved = true;
  }

  function activate(event: MouseEvent) {
    if (disabled || (event.detail !== 0 && moved)) return;
    pressed = true;
    clearTimeout(pressTimer);
    pressTimer = setTimeout(() => (pressed = false), 220);
    onactivate();
  }
  onDestroy(() => clearTimeout(pressTimer));
</script>

<button
  type="button"
  class="control-button"
  class:pressed
  class:primary
  class:large
  class:tile
  class:icon={icon !== undefined && !text}
  aria-label={label}
  title={label}
  disabled={disabled || pending}
  aria-busy={pending || undefined}
  onpointerdown={pointerDown}
  onpointermove={pointerMove}
  onpointerup={() => (origin = null)}
  onpointercancel={() => {
    origin = null;
    moved = true;
  }}
  onclick={activate}
>
  {#if children}
    {@render children()}{#if pending}<span class="spinner tile-spinner" aria-hidden="true"
      ></span>{/if}
  {:else}
    {#if pending}<span class="spinner" aria-hidden="true"></span>{:else if icon}<Icon
        name={icon}
        size={large ? "1.75rem" : "1.3rem"}
      />{/if}
    {#if text}<span aria-hidden="true">{text}</span>{:else if !icon}{label}{/if}
  {/if}
</button>

<style>
  .control-button {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    gap: 0.4rem;
    min-height: var(--hit-target);
    min-width: var(--hit-target);
    padding: 0.45rem 0.85rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
    background: var(--bg-surface-raised);
    color: var(--text-primary);
    font-size: 0.875rem;
    font-weight: 550;
    cursor: pointer;
    touch-action: pan-y;
  }
  .control-button:disabled:not([aria-busy]) {
    opacity: 0.45;
    cursor: default;
  }
  .icon {
    border-radius: 50%;
    padding: 0;
  }
  .primary {
    background: var(--accent-kit);
    color: var(--text-on-accent);
    border-color: var(--accent-kit);
    min-width: 52px;
    min-height: 52px;
  }
  .large {
    width: 64px;
    height: 64px;
  }
  .tile {
    position: relative;
    flex-direction: column;
    align-items: stretch;
    justify-content: start;
    padding: 0;
    overflow: hidden;
    background: var(--bg-surface);
    text-align: start;
  }
  .tile-spinner {
    position: absolute;
    top: 0.5rem;
    inset-inline-end: 0.5rem;
    color: var(--accent-kit);
  }
  .spinner {
    width: 1.2em;
    height: 1.2em;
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
  .pressed {
    transform: translateY(1px) scale(0.97);
    box-shadow: inset 0 0 0 2px var(--focus-ring);
  }
</style>
