<script lang="ts">
  import type { Mark } from "../connection";

  // One connection mark: a tick, a warning, a cross, a spinner, or an empty ring for
  // "can't tell". Each has its own shape, so colour is never the only difference.
  let { kind }: { kind: Mark } = $props();
</script>

<svg class="mark {kind}" viewBox="0 0 24 24" aria-hidden="true">
  {#if kind === "ok"}<circle cx="12" cy="12" r="11" /><path class="cut" d="M7 12.5l3.2 3.2L17 9" />
  {:else if kind === "warn"}<path d="M12 1.5 23 21.5H1z" /><path
      class="cut"
      d="M12 9v5.5M12 18h.01"
    />
  {:else if kind === "error"}<circle cx="12" cy="12" r="11" /><path
      class="cut"
      d="M8 8l8 8M16 8l-8 8"
    />
  {:else if kind === "busy"}<circle class="ring" cx="12" cy="12" r="8" />
  {:else}<circle class="hollow" cx="12" cy="12" r="8" />{/if}
</svg>

<style>
  .mark {
    width: 0.6rem;
    height: 0.6rem;
    flex: none;
    fill: currentColor;
  }
  .mark.ok {
    color: var(--status-ok);
  }
  .mark.warn {
    width: 0.7rem;
    height: 0.7rem;
    color: var(--status-warn);
  }
  .mark.error {
    color: var(--status-error);
  }
  .cut {
    fill: none;
    stroke: var(--bg-surface);
    stroke-width: 3.2;
    stroke-linecap: round;
    stroke-linejoin: round;
  }
  .hollow,
  .ring {
    fill: none;
    stroke: currentColor;
    stroke-width: 3.5;
  }
  .ring {
    stroke-dasharray: 34 50;
    transform-origin: 50% 50%;
  }
  @media (prefers-reduced-motion: no-preference) {
    .ring {
      animation: spin 1s linear infinite;
    }
  }
  @keyframes spin {
    to {
      transform: rotate(360deg);
    }
  }
</style>
