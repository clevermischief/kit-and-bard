<script lang="ts">
  // A player's battery: the smooth chart and, on Activity, the short log or the Advanced
  // periods. compact is the player's page: the chart only. Raw readings are not listed;
  // the export keeps them.
  import { m } from "../paraglide/messages.js";
  import { stretches } from "../battery-curve";
  import { getBatteryOutlook, nearReport } from "../battery-forecast";
  import type { BatteryReport, Outlook } from "../api/types.gen";
  import BatteryAdvanced from "./BatteryAdvanced.svelte";
  import BatteryChart from "./BatteryChart.svelte";
  import BatteryLog from "./BatteryLog.svelte";
  import BatteryOutlook from "./BatteryOutlook.svelte";

  let {
    report,
    compact = false,
    player = "",
  }: { report: BatteryReport; compact?: boolean; player?: string } = $props();
  const KEY = "kb-battery-advanced";
  let all = $derived(stretches(report));
  let advanced = $state(remembered());
  // The forecast is fetched with each report; a failure only leaves it out.
  let outlook = $state<Outlook | null>(null);
  $effect(() => {
    void report;
    const id = player,
      controller = new AbortController();
    if (!id) return;
    const timeout = setTimeout(() => controller.abort(), 15000);
    let stale = false;
    getBatteryOutlook(id, controller.signal)
      .then((next) => {
        if (!stale) outlook = next;
      })
      .catch(() => {
        if (!stale) outlook = null;
      })
      .finally(() => clearTimeout(timeout));
    return () => {
      stale = true;
      clearTimeout(timeout);
      controller.abort();
    };
  });

  function remembered(): boolean {
    try {
      return localStorage.getItem(KEY) === "1";
    } catch {
      return false;
    }
  }
  function remember(on: boolean) {
    advanced = on;
    try {
      localStorage.setItem(KEY, on ? "1" : "0");
    } catch {
      /* A convenience only. */
    }
  }
</script>

{#if outlook?.forecast}
  <!-- The battery ahead, zoomed in to the last while and the forecast; on the player's page it
       stands in for the day and a half, which Activity keeps. -->
  <BatteryOutlook {outlook} />
  <BatteryChart
    report={nearReport(report, outlook.forecast)}
    compact
    forecast={outlook.forecast}
    label={m.battery_forecast_chart_label()}
  />
{/if}
{#if !compact || !outlook?.forecast}<BatteryChart {report} {compact} />{/if}
{#if !compact && all.length > 0}
  {#if player}
    <label class="switch">
      <input
        type="checkbox"
        checked={advanced}
        onchange={(event) => remember(event.currentTarget.checked)}
      />
      {m.battery_adv_switch()}
    </label>
  {/if}
  {#if advanced && player}<BatteryAdvanced {report} stretches={all} {player} />{:else}<BatteryLog
      stretches={all}
    />{/if}
  <details class="about">
    <summary>{m.battery_data_details()}</summary>
    <p>
      {m.battery_counts({
        samples: report.summary.samples,
        readings: report.summary.battery_readings,
        charging: report.summary.charging_readings,
        gaps: report.summary.gaps,
      })}
    </p>
    <p>
      {m.battery_coverage({
        minutes: Math.floor(report.summary.paired_observation_ms / 60000),
        unknown: Math.ceil(report.summary.uncovered_ms / 60000),
      })}
    </p>
  </details>
{/if}

<style>
  .switch {
    display: inline-flex;
    align-items: center;
    gap: 0.5rem;
    min-height: var(--hit-target);
    margin-top: 0.5rem;
    font-size: 0.9rem;
    font-weight: 600;
  }
  .switch input {
    width: 1.1rem;
    height: 1.1rem;
    accent-color: var(--accent-kit);
  }
  .about {
    margin-top: 0.75rem;
    color: var(--text-secondary);
    font-size: 0.8rem;
  }
  .about summary {
    min-height: var(--hit-target);
    display: flex;
    align-items: center;
    cursor: pointer;
    font-weight: 600;
  }
  .about p {
    margin-top: 0.25rem;
  }
</style>
