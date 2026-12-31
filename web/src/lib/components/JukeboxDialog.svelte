<script lang="ts">
  // A dialog on the jukebox page, in the chapter list's style: opens at once, closes on a tap
  // outside, Escape or its close button. A wide one takes most of the screen and its body
  // fills it, so what is inside can fit without scrolling.
  import { onMount, type Snippet } from "svelte";
  import { m } from "../paraglide/messages.js";
  import Icon from "./Icon.svelte";

  let {
    title,
    wide = false,
    full = false,
    onclose,
    children,
  }: {
    title: string;
    wide?: boolean;
    full?: boolean;
    onclose: () => void;
    children: Snippet;
  } = $props();
  let dialog: HTMLDialogElement | undefined;
  onMount(() => {
    const element = dialog;
    element?.showModal();
    return () => element?.close();
  });
  export function close() {
    dialog?.close();
  }
</script>

<dialog
  bind:this={dialog}
  class:wide
  class:full
  aria-label={title}
  {onclose}
  onclick={(event) => {
    if (event.target === dialog) dialog.close();
  }}
>
  <header>
    <strong>{title}</strong>
    <button
      type="button"
      class="close"
      aria-label={m.jukebox_page_close()}
      onclick={() => dialog?.close()}
    >
      <Icon name="close" size="1.6rem" />
    </button>
  </header>
  <div class="body">{@render children()}</div>
</dialog>

<style>
  dialog {
    width: min(36rem, calc(100vw - 2rem));
    max-height: calc(100% - 2rem);
    padding: 0;
    border: 0;
    border-radius: var(--radius-lg);
    background: var(--bg-surface);
    color: var(--text-primary);
    box-shadow: var(--shadow-sheet);
    overflow: hidden;
  }
  dialog[open] {
    display: flex;
    flex-direction: column;
  }
  dialog.wide {
    width: min(60rem, calc(100vw - 2rem));
    height: min(48rem, calc(100% - 2rem));
  }
  dialog.full {
    inset: 0;
    margin: 0;
    width: 100%;
    height: 100%;
    max-width: none;
    max-height: none;
    border-radius: 0;
    padding: env(safe-area-inset-top) env(safe-area-inset-right) env(safe-area-inset-bottom)
      env(safe-area-inset-left);
  }
  .full .body {
    display: flex;
    flex-direction: column;
    gap: 0.5rem;
    padding: 0.5rem;
  }
  .full .body > :global(.cards) {
    flex: 1;
  }
  dialog::backdrop {
    background: var(--backdrop);
  }
  header {
    display: grid;
    grid-template-columns: 1fr auto;
    align-items: center;
    gap: 0.75rem;
    padding: 0.75rem 0.75rem 0.75rem 1rem;
    border-bottom: 1px solid var(--border-subtle);
  }
  header strong {
    font-family: var(--font-heading);
    font-size: 1.15rem;
    overflow-wrap: anywhere;
  }
  .close {
    display: grid;
    place-items: center;
    width: var(--hit-target);
    height: var(--hit-target);
    border: 0;
    border-radius: 50%;
    background: var(--bg-surface-raised);
    color: var(--text-primary);
    cursor: pointer;
  }
  .close:focus-visible {
    outline: 3px solid var(--accent-bard);
    outline-offset: 2px;
  }
  .body {
    flex: 1 1 auto;
    min-height: 0;
    overflow: hidden;
    padding: 1rem;
  }
</style>
