<script lang="ts">
  import { pathForActivity } from "../activity-route";
  import type { BatteryReport } from "../api/types.gen";
  import { getBatteryReport } from "../battery";
  import { m } from "../paraglide/messages.js";
  import Button from "./Button.svelte";
  import BatteryTimeline from "./BatteryTimeline.svelte";

  // The last day and a half of this player's battery on its page, from the passive log.
  // The full history, with longer ranges and every reading, is on Activity.
  let { id, refresh }: { id: string; refresh: string } = $props();
  let report = $state<BatteryReport | null>(null);
  let loading = $state(false);
  let failed = $state(false);
  let attempt = $state(0);
  let retried = false;

  $effect(() => {
    void attempt;
    void refresh;
    const player = id,
      controller = new AbortController();
    let stale = false;
    const timeout = setTimeout(() => controller.abort(), 15000);
    let retry: ReturnType<typeof setTimeout> | undefined;
    loading = true;
    failed = false;
    getBatteryReport(player, 36, controller.signal)
      .then((next) => {
        if (!stale) {
          report = next;
          retried = false;
        }
      })
      // One quiet retry first: a server that was just restarting shouldn't show an error.
      .catch(() => {
        if (stale) return;
        if (retried) {
          failed = true;
          return;
        }
        retried = true;
        retry = setTimeout(() => attempt++, 2000);
      })
      .finally(() => {
        clearTimeout(timeout);
        if (!stale) loading = false;
      });
    return () => {
      stale = true;
      clearTimeout(timeout);
      clearTimeout(retry);
      controller.abort();
    };
  });
</script>

<section class="battery" aria-labelledby="player-battery-heading">
  <h3 id="player-battery-heading">{m.player_page_battery()}</h3>
  {#if report}
    {#if !report.config.enabled}<p class="muted">{m.battery_recording_disabled()}</p>{/if}
    <BatteryTimeline {report} compact player={id} />
  {:else if loading}<p role="status" class="muted">{m.battery_loading()}</p>{/if}
  {#if failed}<div class="failed">
      <p>{m.player_page_battery_failed()}</p>
      <Button
        variant="quiet"
        icon="refresh"
        label={m.conn_try_again()}
        onclick={() => {
          retried = true;
          attempt++;
        }}
      />
    </div>{/if}
  <a class="more" href={pathForActivity({ view: "battery", player: id })}>
    {m.player_page_battery_history()}
  </a>
</section>

<style>
  .battery {
    display: grid;
    gap: 0.6rem;
  }
  h3 {
    font-weight: 650;
  }
  .muted {
    color: var(--text-secondary);
    font-size: 0.875rem;
  }
  .failed {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.5rem;
    font-size: 0.9rem;
  }
  .more {
    display: inline-flex;
    align-items: center;
    min-height: var(--hit-target);
    justify-self: start;
    color: var(--accent-kit);
    font-size: 0.875rem;
    font-weight: 600;
    text-decoration: underline;
    text-underline-offset: 0.2em;
  }
</style>
