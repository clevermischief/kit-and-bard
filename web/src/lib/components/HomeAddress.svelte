<script lang="ts">
  import { m } from "../paraglide/messages.js";
  import { momentText } from "../time-format";

  // The household's public address from the server's address check. It is hidden until
  // asked for, so a shared screenshot does not give it away; the server keeps it in memory only.
  let { address, changedAt, now }: { address: string; changedAt: number; now: number } = $props();
  let shown = $state(false);
</script>

<div class="address">
  <span class="label">{m.diag_address()}</span>
  <span class="value">
    {#if !address}{m.diag_unknown()}
    {:else}
      <span class="number">{shown ? address : m.diag_address_hidden()}</span>
      <button class="toggle" aria-pressed={shown} onclick={() => (shown = !shown)}>
        {shown ? m.diag_address_hide() : m.diag_address_show()}
      </button>
    {/if}
  </span>
  {#if changedAt > 0}<span class="changed">
      {m.diag_address_changed({ time: momentText(changedAt, now) })}
    </span>{/if}
</div>

<style>
  .address {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 0.15rem 1rem;
  }
  .label,
  .changed {
    color: var(--text-secondary);
  }
  .value {
    display: inline-flex;
    align-items: center;
    gap: 0.25rem;
  }
  .number {
    font-variant-numeric: tabular-nums;
    overflow-wrap: anywhere;
  }
  .changed {
    flex-basis: 100%;
    font-size: 0.85rem;
  }
  .toggle {
    min-height: var(--hit-target);
    padding-inline: 0.6rem;
    color: var(--text-primary);
    font-weight: 600;
    text-decoration: underline;
    text-underline-offset: 0.2em;
  }
</style>
