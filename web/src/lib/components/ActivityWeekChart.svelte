<script lang="ts">
  // The last seven days as a calendar: days across, time of day running
  // down (earlier at the top, as in a calendar), one lane per player in its shell colour.
  // Quiet hours fold to a thin dashed band. Hovering a block names the card and the chapter
  // at that point; clicking opens the same details as the list below.
  import type { ActivityDays, DailySession, Entry, PlayerView } from "../api/types.gen";
  import {
    bandLayout,
    chartBlocks,
    entryAt,
    hourBands,
    minuteY,
    type ChartBlock,
  } from "../activity-chart";
  import { playedTitle } from "../history";
  import { shellPaint } from "../player-colours";
  import { m } from "../paraglide/messages.js";
  import { getLocale } from "../paraglide/runtime.js";
  import PixelIcon from "./PixelIcon.svelte";

  let {
    data,
    players,
    days,
    today,
    onopen,
  }: {
    data: ActivityDays;
    players: PlayerView[];
    days: string[];
    today: string;
    onopen: (row: DailySession, opener: HTMLButtonElement) => void;
  } = $props();
  const HOUR = 36,
    FOLD = 14;

  let lanes = $derived(
    players.filter((p) => data.sessions.some((row) => row.session.entries[0]?.player_id === p.id)),
  );
  let blocks = $derived(
    chartBlocks(
      data.sessions,
      days,
      lanes.map((p) => p.id),
      data.timezone,
    ),
  );
  let bands = $derived(hourBands(blocks));
  let layout = $derived(bandLayout(bands, HOUR, FOLD));
  let hourLines = $derived(
    bands.flatMap((band, i) =>
      band.kind === "quiet"
        ? []
        : Array.from({ length: band.to - band.from }, (_, h) => ({
            hour: band.from + h,
            y: (layout.tops[i] ?? 0) + h * HOUR,
          })),
    ),
  );
  let times = $derived(
    new Intl.DateTimeFormat(getLocale(), { timeStyle: "short", timeZone: data.timezone }),
  );
  const hourLabel = new Intl.DateTimeFormat(getLocale(), { hour: "numeric", timeZone: "UTC" });
  const weekday = new Intl.DateTimeFormat(getLocale(), { weekday: "short", timeZone: "UTC" });
  const date = new Intl.DateTimeFormat(getLocale(), { day: "numeric", timeZone: "UTC" });
  let figure: HTMLElement | undefined = $state();
  let tip = $state<{ x: number; y: number; flip: boolean; entry: Entry } | null>(null);

  function paint(colour: string): string {
    try {
      return shellPaint(colour);
    } catch {
      return shellPaint("white");
    }
  }
  function top(block: ChartBlock): number {
    return minuteY(block.start, bands, layout.tops, HOUR, FOLD);
  }
  function height(block: ChartBlock): number {
    return Math.max(4, minuteY(block.end, bands, layout.tops, HOUR, FOLD) - top(block));
  }
  function label(block: ChartBlock): string {
    const first = block.row.session.entries[0];
    return m.activity_chart_session({
      player: first?.player_name ?? "",
      card: first?.card_title || first?.card_id || "",
      from: times.format(block.startMs),
      to: times.format(block.endMs),
    });
  }
  function show(block: ChartBlock, clientX: number, clientY: number, fraction: number) {
    const entry = entryAt(
      block.row.session.entries,
      block.startMs + fraction * (block.endMs - block.startMs),
    );
    if (!entry || !figure) {
      tip = null;
      return;
    }
    const box = figure.getBoundingClientRect(),
      x = clientX - box.left;
    tip = { x, y: clientY - box.top, flip: x > box.width / 2, entry };
  }
  function hover(block: ChartBlock, event: PointerEvent) {
    if (event.pointerType === "touch") return;
    const rect = (event.currentTarget as HTMLElement).getBoundingClientRect();
    show(
      block,
      event.clientX,
      event.clientY,
      rect.height ? (event.clientY - rect.top) / rect.height : 0,
    );
  }
  function focus(block: ChartBlock, event: FocusEvent) {
    const rect = (event.currentTarget as HTMLElement).getBoundingClientRect();
    show(block, rect.right, rect.top, 0);
  }
</script>

{#if bands.length}
  <figure
    class="week"
    bind:this={figure}
    style={`--lanes:${lanes.length};--height:${layout.height}px`}
  >
    <figcaption>
      <h3>{m.activity_chart_title()}</h3>
      <ul class="legend">
        {#each lanes as player (player.id)}<li>
            <span class="swatch" style={`--shell:${paint(player.shell_colour)}`}
            ></span>{player.name}
          </li>{/each}
      </ul>
    </figcaption>
    <div class="grid">
      <span></span>
      {#each days as day (day)}
        <span class="head" class:today={day === today}>
          <span>{weekday.format(new Date(`${day}T12:00:00Z`))}</span><strong>
            {date.format(new Date(`${day}T12:00:00Z`))}
          </strong>
        </span>
      {/each}
      <div class="axis" aria-hidden="true">
        {#each hourLines as line (line.hour)}<span style={`top:${line.y}px`}>
            {hourLabel.format(Date.UTC(2000, 0, 1, line.hour))}
          </span>{/each}
        {#if bands.length}<span style={`top:${layout.height}px`}>
            {hourLabel.format(Date.UTC(2000, 0, 1, (bands.at(-1)?.to ?? 0) % 24))}
          </span>{/if}
      </div>
      {#each days as day (day)}
        <div class="day" class:today={day === today}>
          {#each hourLines as line (line.hour)}<span class="line" style={`top:${line.y}px`}
            ></span>{/each}
          {#each bands as band, i (band.from)}{#if band.kind === "quiet"}<span
                class="fold"
                style={`top:${layout.tops[i]}px`}
              ></span>{/if}{/each}
          {#each blocks.filter((block) => block.day === day) as block (block.key)}
            {@const player = lanes[block.lane]}
            <button
              type="button"
              class="block"
              aria-label={label(block)}
              style={`--lane:${block.lane};top:${top(block)}px;height:${height(block)}px;--shell:${paint(player?.shell_colour ?? "white")}`}
              onpointermove={(event) => hover(block, event)}
              onpointerleave={() => (tip = null)}
              onfocus={(event) => focus(block, event)}
              onblur={() => (tip = null)}
              onclick={(event) => onopen(block.row, event.currentTarget)}
            ></button>
          {/each}
        </div>
      {/each}
    </div>
    {#if tip}
      <div class="tip" class:flip={tip.flip} style={`left:${tip.x}px;top:${tip.y}px`} role="status">
        <strong>{tip.entry.card_title || tip.entry.card_id}</strong>
        <span class="chapter">
          {#if tip.entry.icon_url}<PixelIcon src={tip.entry.icon_url} size={20} />{/if}{playedTitle(
            tip.entry.chapter_title,
            tip.entry.track_title,
          ) || m.history_unknown_chapter()}
        </span>
        <span class="meta">{tip.entry.player_name} · {times.format(tip.entry.started_at)}</span>
      </div>
    {/if}
  </figure>
{/if}

<style>
  .week {
    position: relative;
    margin: 1rem 0 0;
    padding: 0.75rem 0.9rem 1.2rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
    background: var(--bg-surface);
  }
  figcaption {
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    justify-content: space-between;
    gap: 0.4rem 1rem;
    margin-bottom: 0.6rem;
  }
  h3 {
    margin: 0;
    font-family: var(--font-heading);
    font-size: 1rem;
    font-weight: 700;
  }
  .legend {
    display: flex;
    flex-wrap: wrap;
    gap: 0.25rem 0.8rem;
    margin: 0;
    padding: 0;
    list-style: none;
    color: var(--text-secondary);
    font-size: var(--font-size-min);
  }
  .legend li {
    display: inline-flex;
    align-items: center;
    gap: 0.35rem;
  }
  .swatch {
    width: 0.7rem;
    height: 0.7rem;
    border-radius: 3px;
    background: var(--shell);
    border: 1px solid var(--shell-outline);
  }
  .grid {
    display: grid;
    grid-template-columns: 2.6rem repeat(7, minmax(0, 1fr));
    column-gap: 2px;
  }
  .head {
    display: grid;
    justify-items: center;
    padding-bottom: 0.35rem;
    color: var(--text-secondary);
    font-size: var(--font-size-min);
    line-height: 1.2;
  }
  .head strong {
    color: var(--text-primary);
    font-size: 0.9rem;
  }
  .head.today strong {
    color: var(--accent-kit);
  }
  .axis {
    position: relative;
    height: var(--height);
  }
  .axis span {
    position: absolute;
    inset-inline-end: 0.35rem;
    transform: translateY(-50%);
    color: var(--text-secondary);
    font-size: 0.7rem;
    font-variant-numeric: tabular-nums;
    white-space: nowrap;
  }
  .day {
    position: relative;
    height: var(--height);
    border-radius: 4px;
    background: var(--bg-surface-raised);
  }
  .day.today {
    box-shadow: inset 0 0 0 1px color-mix(in srgb, var(--accent-kit) 45%, transparent);
  }
  .line {
    position: absolute;
    inset-inline: 0;
    border-top: 1px solid var(--border-subtle);
  }
  /* Folded quiet hours: hatched, so they never read as ordinary empty time. */
  .fold {
    position: absolute;
    inset-inline: 0;
    height: 14px;
    border-block: 1px dashed var(--border-subtle);
    background: repeating-linear-gradient(
      135deg,
      var(--bg-surface) 0 4px,
      var(--border-subtle) 4px 5px
    );
  }
  .block {
    position: absolute;
    min-height: 0;
    padding: 0;
    inset-inline-start: calc(var(--lane) * 100% / var(--lanes) + 1px);
    width: calc(100% / var(--lanes) - 2px);
    border: 1px solid var(--shell-outline);
    border-radius: 4px;
    background: var(--shell);
    cursor: pointer;
  }
  .block:hover,
  .block:focus-visible {
    outline: 2px solid var(--text-primary);
    outline-offset: 1px;
    z-index: 1;
  }
  .tip {
    position: absolute;
    z-index: 2;
    display: grid;
    gap: 0.15rem;
    max-width: 16rem;
    padding: 0.5rem 0.65rem;
    transform: translate(0.75rem, -50%);
    pointer-events: none;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
    background: var(--bg-surface);
    box-shadow: var(--shadow-raised);
    font-size: 0.85rem;
  }
  .tip.flip {
    transform: translate(calc(-100% - 0.75rem), -50%);
  }
  .chapter {
    display: flex;
    align-items: center;
    gap: 0.35rem;
  }
  .chapter :global(.pixel-icon) {
    flex: none;
    border-radius: 3px;
    background: var(--icon-screen);
  }
  .meta {
    color: var(--text-secondary);
    font-size: var(--font-size-min);
  }
</style>
