<script lang="ts">
  // Two quiet lines under the volume control: the mode the player is in with the loudest
  // it allows now, then when the other mode starts and its limit. Times are the player's own
  // clock. Always two lines, each kept to one, so tiles side by side stay the same height.
  import type { DayNightState } from "../day-night";
  import { clockTime } from "../time-format";
  import { m } from "../paraglide/messages.js";
  import Icon from "./Icon.svelte";

  let { info }: { info: DayNightState } = $props();
  let day = $derived(info.mode === "day");
  let now = $derived.by(() => {
    if (info.max === null) return day ? m.day_night_day() : m.day_night_night();
    return day ? m.day_night_day_max({ max: info.max }) : m.day_night_night_max({ max: info.max });
  });
  let next = $derived.by(() => {
    if (info.nextAt === null) return "";
    const time = clockTime(info.nextAt);
    if (info.nextMax === null)
      return day ? m.day_night_next_night({ time }) : m.day_night_next_day({ time });
    return day
      ? m.day_night_next_night_max({ time, max: info.nextMax })
      : m.day_night_next_day_max({ time, max: info.nextMax });
  });
</script>

<p class="day-night">
  <span class="now">
    <Icon name={day ? "sun" : "moon"} size="1.1em" /><span class="fit">{now}</span>
  </span>
  <span class="next fit">{next}</span>
</p>

<style>
  .day-night {
    display: grid;
    gap: 0.1rem;
    margin: -0.35rem 0 0;
    font-size: 0.875rem;
    color: var(--text-secondary);
    min-width: 0;
  }
  .now {
    display: flex;
    align-items: center;
    gap: 0.35rem;
    color: var(--text-primary);
    font-weight: 550;
  }
  .now :global(svg) {
    flex: none;
  }
  .fit {
    min-width: 0;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  /* An unknown switch time still keeps its line. */
  .next {
    min-height: 1lh;
    padding-inline-start: 1.45em;
  }
</style>
