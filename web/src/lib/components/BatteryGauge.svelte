<script lang="ts">
  import { m } from "../paraglide/messages.js";
  import { getLocale } from "../paraglide/runtime.js";
  import Icon from "./Icon.svelte";

  // The bar keeps its width whether or not the player is charging: charging shows as a bolt in
  // the fixed-width reading and a moving stripe on the fill.
  let {
    battery,
    charging,
    compact = false,
  }: { battery: number | null; charging: boolean | null; compact?: boolean } = $props();
  const percent = new Intl.NumberFormat(getLocale(), {
    style: "percent",
    maximumFractionDigits: 0,
  });
  let level = $derived(battery === null ? m.player_unknown() : percent.format(battery / 100));
  let low = $derived(battery !== null && battery <= 20);
</script>

<span
  class="gauge"
  class:compact
  role="img"
  aria-label={charging ? m.battery_gauge_charging({ level }) : m.battery_gauge({ level })}
>
  <span class="track" aria-hidden="true">
    <i class:low class:charging style={`width:${battery ?? 0}%`}></i>
  </span>
  <span class="reading" class:low aria-hidden="true">
    {#if charging}<Icon name="bolt" size="0.9rem" />{/if}{level}
  </span>
</span>

<style>
  .gauge {
    display: flex;
    align-items: center;
    gap: 0.45rem;
    min-width: 0;
    font-size: 0.8rem;
    color: var(--text-secondary);
  }
  .track {
    flex: 1;
    height: 6px;
    min-width: 30px;
    background: var(--border-subtle);
    border-radius: 8px;
    overflow: hidden;
  }
  .track i {
    height: 100%;
    display: block;
    background: var(--status-ok);
  }
  .track i.low {
    background: var(--status-warn);
  }
  .track i.charging {
    background-image: linear-gradient(
      110deg,
      transparent 0 40%,
      color-mix(in srgb, var(--bg-surface) 45%, transparent) 50%,
      transparent 60% 100%
    );
    background-size: 200% 100%;
    animation: charge 2.4s linear infinite;
  }
  .reading {
    display: inline-flex;
    align-items: center;
    justify-content: flex-end;
    gap: 0.1rem;
    min-width: 3.6rem;
    font-variant-numeric: tabular-nums;
  }
  .reading.low {
    color: var(--status-warn);
    font-weight: 600;
  }
  .reading :global(svg) {
    color: var(--status-ok);
  }
  .compact {
    gap: 0.3rem;
    font-size: var(--font-size-min);
  }
  .compact .track {
    flex: none;
    width: 1.6rem;
    height: 0.7rem;
    min-width: 0;
    border: 1.5px solid var(--text-secondary);
    border-radius: 3px;
    background: transparent;
    padding: 1px;
  }
  .compact .track i {
    border-radius: 1px;
  }
  .compact .reading {
    min-width: 2.9rem;
    justify-content: flex-start;
  }
  @keyframes charge {
    from {
      background-position: 100% 0;
    }
    to {
      background-position: -100% 0;
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .track i.charging {
      animation: none;
    }
  }
</style>
