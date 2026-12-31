<script lang="ts">
  // The one-line answer above the battery chart: when it will be full, or, if it keeps
  // playing, when it will run out; then whether the forecast has proved itself on this player.
  import type { Outlook } from "../api/types.gen";
  import { closeChecks, reaches } from "../battery-forecast";
  import { m } from "../paraglide/messages.js";
  import { getLocale } from "../paraglide/runtime.js";

  let { outlook }: { outlook: Outlook } = $props();
  const today = new Intl.DateTimeFormat(getLocale(), { hour: "numeric", minute: "2-digit" });
  const later = new Intl.DateTimeFormat(getLocale(), {
    weekday: "short",
    hour: "numeric",
    minute: "2-digit",
  });

  function time(at: number): string {
    return new Date(at).toDateString() === new Date().toDateString()
      ? today.format(at)
      : later.format(at);
  }

  let ahead = $derived(outlook.forecast);
  let answer = $derived.by(() => {
    if (!ahead) return "";
    if (!reaches(ahead))
      return ahead.kind === "charging"
        ? m.battery_forecast_full_far()
        : m.battery_forecast_empty_far();
    const parts = {
      time: time(ahead.ends.at),
      earliest: time(ahead.ends.earliest),
      latest: time(ahead.ends.latest),
    };
    return ahead.kind === "charging"
      ? m.battery_forecast_full(parts)
      : m.battery_forecast_empty(parts);
  });
  let tolerance = $derived(
    ahead?.kind === "charging"
      ? m.battery_forecast_minutes({ count: outlook.record.tolerance })
      : m.battery_forecast_points({ count: outlook.record.tolerance }),
  );
  let trust = $derived(
    outlook.record.validated
      ? m.battery_forecast_validated({ count: outlook.record.checks.length, tolerance })
      : outlook.record.checks.length > 0
        ? m.battery_forecast_early_record({
            close: closeChecks(outlook.record),
            count: outlook.record.checks.length,
            tolerance,
          })
        : m.battery_forecast_early(),
  );
</script>

{#if ahead}
  <p class="answer">{answer}</p>
  <p class="trust" class:early={!outlook.record.validated}>{trust}</p>
{/if}

<style>
  .answer {
    font-weight: 650;
    font-variant-numeric: tabular-nums;
  }
  .trust {
    color: var(--text-secondary);
    font-size: 0.8rem;
  }
  .trust.early::before {
    content: "";
    display: inline-block;
    width: 0.5rem;
    height: 0.5rem;
    margin-inline-end: 0.35rem;
    border-radius: 50%;
    background: var(--status-warn);
    vertical-align: middle;
  }
</style>
