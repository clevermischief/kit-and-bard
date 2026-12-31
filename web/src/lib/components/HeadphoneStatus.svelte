<script lang="ts">
  import type { PlayerView } from "../api/types.gen";
  import { m } from "../paraglide/messages.js";
  import Icon from "./Icon.svelte";
  import { headphoneLimitLabel } from "../headphone-limit";

  let {
    player,
    compact = false,
    help = false,
  }: { player: PlayerView; compact?: boolean; help?: boolean } = $props();
  let route = $derived(player.connection === "online" ? player.headphone_connection : "");
  let wired = $derived(route === "wired" || route === "both");
  let bluetooth = $derived(route === "bluetooth" || route === "both");
  let label = $derived(
    route === "both" ? m.hp_both() : wired ? m.hp_wired() : m.battery_adv_bluetooth(),
  );
  let short = $derived(
    route === "both" ? m.hp_both_short() : wired ? m.hp_wired_short() : m.hp_bluetooth_short(),
  );
  let saved = $derived(player.headphone_volume_limited);
</script>

{#if wired || bluetooth}
  {#if compact}
    <span class="compact">
      <Icon name="headphones" size="1rem" /><span aria-hidden="true">{short}</span><span
        class="sr-only"
      >
        {label}
      </span>
    </span>
  {:else}
    <div class="details">
      <span class="line"><Icon name="headphones" size="1.1rem" />{label}</span>
      {#if wired}
        <span>{headphoneLimitLabel(saved)}</span>
        {#if help && saved === false}<span>{m.hp_limit_where()}</span>{/if}
      {/if}
      {#if bluetooth}<span>{m.hp_bluetooth_help()}</span>{/if}
    </div>
  {/if}
{/if}

<style>
  .compact,
  .line {
    display: inline-flex;
    align-items: center;
    gap: 0.3rem;
  }
  .compact {
    color: var(--text-secondary);
    font-size: var(--font-size-min);
  }
  .details {
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    gap: 0.2rem 0.65rem;
    color: var(--text-secondary);
    font-size: 0.875rem;
  }
  .line {
    font-weight: 600;
    color: var(--text-primary);
  }
</style>
