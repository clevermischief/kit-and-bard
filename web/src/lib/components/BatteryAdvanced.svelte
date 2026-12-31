<script lang="ts">
  // Advanced battery view: periods in which nothing that uses power changed, newest
  // first, with the card from History. Loaded only when the parent turns Advanced on.
  import type { BatteryReport, Entry } from "../api/types.gen";
  import { periods, type Period, type PowerState } from "../battery-advanced";
  import type { Stretch } from "../battery-curve";
  import { getHistory, historyPageQuery, historyQuery, localDate } from "../history";
  import { m } from "../paraglide/messages.js";
  import { getLocale } from "../paraglide/runtime.js";

  let {
    report,
    stretches,
    player,
  }: { report: BatteryReport; stretches: readonly Stretch[]; player: string } = $props();
  const SHOWN = 200;
  let entries = $state<Entry[]>([]);
  let loading = $state(true),
    failed = $state(false);
  const time = new Intl.DateTimeFormat(getLocale(), { timeStyle: "short" });
  const day = new Intl.DateTimeFormat(getLocale(), {
    weekday: "short",
    month: "short",
    day: "numeric",
  });

  $effect(() => {
    const controller = new AbortController(),
      from = report.from,
      to = report.to,
      id = player;
    loading = true;
    failed = false;
    entries = [];
    void (async () => {
      try {
        const query = historyQuery(localDate(new Date(from)), localDate(new Date(to)), id);
        const found: Entry[] = [];
        let cursor = "";
        for (let page = 0; page < 20; page++) {
          const next = await getHistory(historyPageQuery(query, cursor), controller.signal);
          found.push(...next.entries);
          cursor = next.next;
          if (!cursor) break;
        }
        entries = found;
      } catch {
        if (!controller.signal.aborted) failed = true;
      } finally {
        if (!controller.signal.aborted) loading = false;
      }
    })();
    return () => controller.abort();
  });

  let all = $derived(loading ? [] : periods(report, stretches, entries).toReversed());
  let shown = $derived(all.slice(0, SHOWN));
  // Newest day first; a period belongs to the day it started.
  let days = $derived(
    shown.reduce<{ key: string; items: Period[] }[]>((groups, p) => {
      const key = localDate(new Date(p.from)),
        last = groups.at(-1);
      if (last?.key === key) last.items.push(p);
      else groups.push({ key, items: [p] });
      return groups;
    }, []),
  );
  const heading = new Intl.DateTimeFormat(getLocale(), {
    weekday: "long",
    month: "short",
    day: "numeric",
  });

  function span(p: Period): string {
    const from = new Date(p.from),
      to = new Date(p.to);
    const start =
      from.toDateString() === to.toDateString()
        ? time.format(from)
        : `${day.format(from)} ${time.format(from)}`;
    return `${start} – ${time.format(to)}`;
  }
  function minutes(p: Period): string {
    const total = Math.round((p.to - p.from) / 60_000);
    return total < 60
      ? m.battery_adv_minutes({ minutes: String(total) })
      : m.battery_adv_hours({ hours: String(Math.floor(total / 60)), minutes: String(total % 60) });
  }
  function chips(s: PowerState): string[] {
    const out = [s.card ? s.card : m.battery_adv_nothing()];
    if (s.volume !== null) out.push(m.battery_adv_volume({ step: String(s.volume) }));
    if (s.charging) out.push(m.battery_adv_charging());
    if (s.dayMode !== null) out.push(s.dayMode ? m.battery_adv_day() : m.battery_adv_night());
    if (s.nightlight !== null)
      out.push(s.nightlight ? m.battery_adv_light_on() : m.battery_adv_light_off());
    if (s.headphones) out.push(m.battery_adv_headphones());
    if (s.bluetooth) out.push(m.battery_adv_bluetooth());
    if (s.streaming) out.push(m.battery_adv_streaming());
    if (s.sleepTimer) out.push(m.battery_adv_sleep());
    if (s.brightness !== null) out.push(m.battery_adv_brightness({ level: String(s.brightness) }));
    if (s.dimAfter !== null) out.push(m.battery_adv_dims({ seconds: String(s.dimAfter) }));
    return out;
  }
</script>

<section class="advanced" aria-labelledby="battery-advanced-title">
  <h4 id="battery-advanced-title">{m.battery_adv_title()}</h4>
  <p class="muted">{m.battery_adv_help()}</p>
  {#if loading}<p role="status" class="muted">{m.battery_loading()}</p>
  {:else}
    {#if failed}<p class="muted">{m.battery_adv_no_history()}</p>{/if}
    {#each days as group (group.key)}
      <h5>{heading.format(new Date(`${group.key}T12:00:00`))}</h5>
      <ol>
        {#each group.items as p (`${p.kind}-${p.from}`)}
          {#if p.kind === "off"}
            <li class="off">
              {m.battery_adv_off({
                span: span(p),
                before: String(p.before),
                after: String(p.after),
              })}
            </li>
          {:else}
            <li>
              <div class="head">
                <strong>{span(p)}</strong><span>{minutes(p)}</span>
                <span class="level">
                  {m.battery_adv_level({ start: String(p.start), end: String(p.end) })}
                </span>
                {#if p.rate !== null && p.rate > 0}<span class="rate">
                    {m.battery_adv_rate({ rate: String(p.rate) })}
                  </span>{/if}
              </div>
              <div class="chips">
                {#each chips(p.state) as chip, i (i)}<span class:card={i === 0}>{chip}</span>{/each}
              </div>
            </li>
          {/if}
        {/each}
      </ol>
    {/each}
    {#if all.length > SHOWN}<p class="muted">{m.battery_adv_more({ count: String(SHOWN) })}</p>{/if}
  {/if}
</section>

<style>
  .advanced {
    display: grid;
    gap: 0.4rem;
    margin-top: 1rem;
  }
  h4 {
    font-weight: 650;
  }
  h5 {
    margin-top: 0.5rem;
    font-size: 0.85rem;
    font-weight: 650;
    color: var(--text-secondary);
  }
  .muted {
    color: var(--text-secondary);
    font-size: 0.8rem;
  }
  ol {
    display: grid;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
    background: var(--bg-surface);
    overflow: hidden;
  }
  li {
    display: grid;
    gap: 0.3rem;
    padding: 0.55rem 0.75rem;
    border-top: 1px solid var(--border-subtle);
    font-size: 0.85rem;
  }
  li:first-child {
    border-top: 0;
  }
  li.off {
    color: var(--text-secondary);
    font-size: 0.8rem;
    background: color-mix(in srgb, var(--text-secondary) 6%, transparent);
  }
  .head {
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    gap: 0.2rem 0.6rem;
  }
  .head span {
    color: var(--text-secondary);
  }
  .head .level {
    color: var(--text-primary);
    font-weight: 600;
    font-variant-numeric: tabular-nums;
  }
  .chips {
    display: flex;
    flex-wrap: wrap;
    gap: 0.3rem;
  }
  .chips span {
    padding: 0.05rem 0.5rem;
    border: 1px solid var(--border-subtle);
    border-radius: 999px;
    color: var(--text-secondary);
    font-size: 0.78rem;
  }
  .chips .card {
    color: var(--text-primary);
    font-weight: 600;
    max-width: 100%;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
</style>
