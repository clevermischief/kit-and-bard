<script lang="ts">
  import type { PlayerCommander } from "../player-commander.svelte";
  import { m } from "../paraglide/messages.js";
  import Icon from "./Icon.svelte";
  import ControlButton from "./ControlButton.svelte";

  // One quiet line for progress and success; failures stay until dismissed or the next attempt.
  let { commander }: { commander: PlayerCommander } = $props();
  let text = $derived(
    commander.status === "sending"
      ? m.controls_sending()
      : commander.status === "waiting"
        ? m.controls_waiting()
        : commander.status === "light_sent"
          ? m.light_sent()
          : commander.status === "observed"
            ? m.controls_observed()
            : "",
  );
  let failure = $derived(
    commander.failure === "changed"
      ? m.controls_changed()
      : commander.failure === "unavailable"
        ? m.controls_unavailable()
        : commander.failure === "navigation_unavailable"
          ? m.navigation_unavailable()
          : commander.failure === "unresponsive"
            ? m.controls_unresponsive()
            : commander.failure
              ? m.controls_unconfirmed()
              : "",
  );
</script>

<p class="feedback" class:empty={!text} role="status" aria-live="polite">
  {#if text}{#if commander.status === "observed"}<Icon name="check" />{/if}{text}{/if}
</p>
{#if failure}
  <div class="failure" role="alert">
    <Icon name="alert" />
    <p>{failure}</p>
    {#if commander.failure === "unresponsive"}<ControlButton
        label={m.controls_refresh()}
        icon="refresh"
        text={m.controls_refresh()}
        pending={commander.isPending("refresh")}
        onactivate={() => void commander.send("refresh")}
      />{/if}<button
      aria-label={m.card_close()}
      title={m.card_close()}
      onclick={() => commander.dismiss()}
    >
      <Icon name="close" />
    </button>
  </div>
{/if}

<style>
  .feedback {
    display: flex;
    align-items: center;
    justify-content: center;
    gap: 0.35rem;
    font-size: 0.85rem;
    color: var(--text-secondary);
  }
  /* Kept in the page (not display: none) so screen readers still hear its next update. */
  .empty {
    position: absolute;
    width: 1px;
    height: 1px;
    overflow: hidden;
  }
  .feedback :global(svg) {
    color: var(--status-ok);
  }
  .failure {
    display: flex;
    align-items: flex-start;
    gap: 0.5rem;
    padding: 0.5rem 0.25rem 0.5rem 0.75rem;
    border: 1px solid color-mix(in srgb, var(--status-warn) 40%, var(--border-subtle));
    border-radius: var(--radius-md);
    background: color-mix(in srgb, var(--status-warn) 9%, var(--bg-surface));
    font-size: 0.875rem;
  }
  .failure > :global(svg) {
    color: var(--status-warn);
    margin-top: 0.15rem;
  }
  .failure {
    align-items: center;
    flex-wrap: wrap;
  }
  .failure p {
    flex: 1 1 10rem;
    padding-block: 0.1rem;
  }
  .failure button {
    display: grid;
    place-items: center;
    min-width: var(--hit-target);
    margin-block: -0.5rem;
    color: var(--text-secondary);
  }
</style>
