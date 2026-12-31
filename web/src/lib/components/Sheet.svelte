<script lang="ts">
  import { onMount, type Snippet } from "svelte";
  import { m } from "../paraglide/messages.js";
  import Icon from "./Icon.svelte";

  // A modal panel: a bottom sheet on phones (thumb reach, safe-area aware), a centred dialog on wider screens.
  let {
    title,
    labelledby,
    size = "narrow",
    onclose,
    guard,
    children,
    footer,
  }: {
    title: string;
    labelledby?: string;
    size?: "narrow" | "wide" | "page";
    onclose: () => void;
    // guard is asked before the parent closes the sheet by its cross, Escape or a press
    // outside. Answering true keeps it open: there is something they would lose.
    guard?: (() => boolean) | undefined;
    children: Snippet;
    footer?: Snippet | undefined;
  } = $props();
  let dialog: HTMLDialogElement;
  let body: HTMLDivElement;
  const id = $props.id();

  export function close() {
    dialog.close();
  }
  function leave() {
    if (!guard?.()) dialog.close();
  }
  export function scrollToTop() {
    body.scrollTop = 0;
  }
  export function focusClose() {
    dialog.querySelector<HTMLButtonElement>(".sheet-close")?.focus();
  }

  // A press that starts and ends outside the panel closes it, like tapping the dimmed page.
  function outside(event: PointerEvent) {
    if (event.target !== dialog) return;
    const r = dialog.getBoundingClientRect();
    if (
      event.clientX < r.left ||
      event.clientX > r.right ||
      event.clientY < r.top ||
      event.clientY > r.bottom
    )
      leave();
  }

  onMount(() => {
    const root = document.documentElement;
    const overflow = root.style.overflow;
    root.style.overflow = "hidden";
    dialog.showModal();
    return () => {
      if (dialog.open) dialog.close();
      root.style.overflow = overflow;
    };
  });
</script>

<dialog
  bind:this={dialog}
  class="sheet {size}"
  aria-labelledby={labelledby ?? id + "-title"}
  {onclose}
  oncancel={(event) => {
    if (guard?.()) event.preventDefault();
  }}
  onpointerdown={outside}
>
  <header class="sheet-header">
    <span class="grabber" aria-hidden="true"></span>
    <h2 id={id + "-title"} class="sheet-title">{title}</h2>
    <button
      class="sheet-close"
      type="button"
      aria-label={m.card_close()}
      title={m.card_close()}
      onclick={leave}
    >
      <Icon name="close" size="1.4rem" />
    </button>
  </header>
  <div class="sheet-body" bind:this={body}>{@render children()}</div>
  {#if footer}<footer class="sheet-footer">{@render footer()}</footer>{/if}
</dialog>

<style>
  .sheet {
    display: none;
    margin: auto;
    padding: 0;
    width: min(32rem, calc(100vw - 2rem));
    max-height: calc(100dvh - 2rem);
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-lg);
    background: var(--bg-surface);
    color: var(--text-primary);
    box-shadow: var(--shadow-raised);
    overflow: hidden;
    overscroll-behavior: contain;
  }
  .sheet[open] {
    display: flex;
    flex-direction: column;
  }
  .wide {
    width: min(820px, calc(100vw - 2rem));
  }
  .sheet-header {
    position: relative;
    display: flex;
    align-items: center;
    gap: 0.5rem;
    padding: 0.5rem 0.5rem 0.5rem 1.25rem;
    border-bottom: 1px solid var(--border-subtle);
  }
  .sheet-title {
    flex: 1;
    min-width: 0;
    font-family: var(--font-heading);
    font-size: 1.05rem;
    font-weight: 700;
    overflow-wrap: anywhere;
  }
  .sheet-close {
    display: grid;
    place-items: center;
    width: var(--hit-target);
    height: var(--hit-target);
    border-radius: 999px;
    color: var(--text-secondary);
  }
  .grabber {
    display: none;
  }
  .sheet-body {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
    overscroll-behavior: contain;
    padding: 1.1rem 1.25rem 1.25rem;
  }
  .sheet-footer {
    display: flex;
    flex-wrap: wrap;
    gap: 0.5rem;
    padding: 0.75rem 1.25rem;
    border-top: 1px solid var(--border-subtle);
    background: var(--bg-surface);
  }
  @media (max-width: 639px) {
    .sheet,
    .wide {
      width: 100%;
      max-width: 100%;
      max-height: 92dvh;
      margin: auto 0 0;
      border-inline: 0;
      border-bottom: 0;
      border-radius: var(--radius-lg) var(--radius-lg) 0 0;
      box-shadow: var(--shadow-sheet);
    }
    .sheet[open] {
      animation: rise 220ms cubic-bezier(0.2, 0.8, 0.2, 1);
    }
    .sheet-header {
      padding-top: 1rem;
    }
    .grabber {
      display: block;
      position: absolute;
      top: 0.4rem;
      left: 50%;
      width: 2.5rem;
      height: 0.3rem;
      margin-left: -1.25rem;
      border-radius: 999px;
      background: var(--border-subtle);
    }
    .sheet-body {
      padding: 1rem 1rem 1.25rem;
    }
    .sheet-body:last-child,
    .sheet-footer {
      padding-bottom: max(1rem, env(safe-area-inset-bottom));
    }
    .sheet-footer {
      padding-inline: 1rem;
    }
  }
  .sheet.page {
    inset: 0;
    margin: 0;
    width: 100%;
    max-width: 100%;
    height: 100dvh;
    max-height: 100dvh;
    border: 0;
    border-radius: 0;
    background: var(--bg-page);
    box-shadow: none;
    animation: none;
  }
  .page .sheet-header,
  .page .sheet-body {
    width: min(100%, 54rem);
    margin-inline: auto;
    box-sizing: border-box;
  }
  .page .sheet-header {
    padding-top: max(0.8rem, env(safe-area-inset-top));
  }
  .page .grabber {
    display: none;
  }
  @keyframes rise {
    from {
      transform: translateY(100%);
    }
  }
</style>
