<script lang="ts">
  // Whether the drawing is kept on this server. After a change elsewhere (another tab or
  // device), the parent chooses: open that version, or keep this one as a new drawing.
  import { m } from "../paraglide/messages.js";
  import { errorLabel } from "../builder-labels";
  import type { DrawingKeeper } from "../pixel-drawings";
  import Button from "./Button.svelte";
  import Icon from "./Icon.svelte";
  import Notice from "./Notice.svelte";

  let {
    keeper,
    version,
    onopen,
  }: { keeper: DrawingKeeper; version: number; onopen: (id: number) => void } = $props();
  const state = $derived.by(() => {
    void version;
    return { state: keeper.state, error: keeper.error, id: keeper.id };
  });
  const reason = (code: string) =>
    code === "request_failed" ? m.builder_load_failed() : errorLabel(code);
</script>

{#if state.state === "conflict"}
  <Notice tone="warn">
    {m.pixel_drawing_changed_elsewhere()}
    <Button label={m.pixel_drawing_open_newer()} onclick={() => onopen(state.id)} />
    <Button label={m.pixel_drawing_keep_mine()} onclick={() => void keeper.saveAsNew()} />
  </Notice>
{:else if state.state === "failed"}
  <Notice tone="error">
    {m.pixel_drawing_not_kept({ reason: reason(state.error) })}
    <Button label={m.builder_retry()} onclick={() => void keeper.flush()} />
  </Notice>
{:else}
  <p class="status" class:kept={state.state === "kept"} role="status">
    {#if state.state === "kept"}<Icon name="check" />{:else if state.state !== "idle"}<span
        class="dot"
        aria-hidden="true"
      ></span>{/if}
    <span>
      {state.state === "pending" || state.state === "saving"
        ? m.pixel_drawing_keeping()
        : state.state === "kept"
          ? m.pixel_drawing_kept()
          : m.pixel_drawing_idle()}
    </span>
  </p>
{/if}

<style>
  .status {
    display: inline-flex;
    align-items: center;
    gap: 0.4rem;
    padding: 0.3rem 0.75rem;
    border: 1px solid var(--border-subtle);
    border-radius: 999px;
    background: var(--bg-surface);
    color: var(--text-secondary);
    font-size: 0.85rem;
  }
  .status.kept {
    color: var(--status-ok);
    border-color: color-mix(in srgb, var(--status-ok) 40%, var(--border-subtle));
  }
  .dot {
    width: 0.55rem;
    height: 0.55rem;
    border-radius: 50%;
    background: var(--accent-kit);
    animation: pulse 1s ease-in-out infinite alternate;
  }
  @keyframes pulse {
    to {
      opacity: 0.3;
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .dot {
      animation: none;
    }
  }
</style>
