<script lang="ts">
  import { tick } from "svelte";
  import { SvelteSet } from "svelte/reactivity";
  import type { ActivityDays, DailySession, PlayerView } from "../api/types.gen";
  import { activeActivityRows, activityDayGroups } from "../activity";
  import { m } from "../paraglide/messages.js";
  import { dateTime } from "../time-format";
  import { decodeShellColour, shellPaint } from "../player-colours";
  import ActivityPlaybackDetails from "./ActivityPlaybackDetails.svelte";
  import ActivityWeekChart from "./ActivityWeekChart.svelte";
  import PlayerHardware from "./PlayerHardware.svelte";

  // week: the seven days to chart, only for the 7-day range; today marks the current column.
  let {
    data,
    players,
    week = null,
    today = "",
  }: {
    data: ActivityDays;
    players: PlayerView[];
    week?: string[] | null;
    today?: string;
  } = $props();
  let chosen = $state<DailySession | null>(null);
  let opener: HTMLButtonElement | undefined;
  let days = $derived(activityDayGroups(data));
  let active = $derived(activeActivityRows(data.sessions, players, Date.now()));
  // Each row starts with the player drawn in its shell colour, then the card's cover, so who
  // listened to what is seen before it is read.
  let byId = $derived(new Map(players.map((player) => [player.id, player])));
  const failedCovers = new SvelteSet<string>();
  let hours = $derived(dateTime({ timeStyle: "short", timeZone: data.timezone }));
  const dayLabel = dateTime({ dateStyle: "full", timeZone: "UTC" });

  function paint(colour: string): string {
    try {
      return shellPaint(colour);
    } catch {
      return shellPaint("white");
    }
  }
  function jacket(colour: string): boolean {
    try {
      return decodeShellColour(colour) !== "white";
    } catch {
      return false;
    }
  }

  async function close() {
    chosen = null;
    await tick();
    if (opener?.isConnected) opener.focus();
  }
</script>

{#if week}
  <ActivityWeekChart
    {data}
    {players}
    days={week}
    {today}
    onopen={(row, button) => {
      opener = button;
      chosen = row;
    }}
  />
{/if}

{#each days as { day, rows } (day)}
  <h3>{dayLabel.format(new Date(`${day}T12:00:00Z`))}</h3>
  <ol>
    {#each rows as row (row.session.id)}
      {@const item = row.session.entries[0]}
      {@const player = item ? byId.get(item.player_id) : undefined}
      {#if item}
        <li>
          <button
            type="button"
            onclick={(event) => {
              opener = event.currentTarget;
              chosen = row;
            }}
          >
            <span class="who" title={item.player_name}>
              {#if player}<span
                  class="drawing"
                  style={`--player-shell:${paint(player.shell_colour)}`}
                >
                  <PlayerHardware
                    mini={player.model === "mini" || player.model === "minie"}
                    jacket={jacket(player.shell_colour)}
                  />
                </span>{/if}
              {#if item.cover_url && !failedCovers.has(item.cover_url)}
                <img
                  class="cover"
                  src={item.cover_url}
                  alt=""
                  loading="lazy"
                  decoding="async"
                  referrerpolicy="no-referrer"
                  onerror={() => failedCovers.add(item.cover_url)}
                />
              {:else}<span class="cover blank" aria-hidden="true"></span>{/if}
              <span class="title">
                {item.card_title || item.card_id}<span class="player">{item.player_name}</span>
              </span>
            </span>
            <span class="time">
              {hours.format(row.session.started_at)} – {hours.format(row.session.ended_at)}
              {#if active.has(row)}<small>{m.activity_live()}</small>{/if}
            </span>
          </button>
        </li>
      {/if}
    {/each}
  </ol>
{/each}

{#if chosen && players.some((player) => player.id === chosen?.session.entries[0]?.player_id)}
  {#key chosen.session.id}
    <ActivityPlaybackDetails
      session={chosen.session}
      timezone={data.timezone}
      {players}
      onclose={() => void close()}
    />
  {/key}
{/if}

<style>
  h3 {
    margin: 1.25rem 0 0.5rem;
    font-family: var(--font-heading);
    font-size: 1rem;
    font-weight: 700;
  }
  ol {
    list-style: none;
    margin: 0;
    padding: 0;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
    background: var(--bg-surface);
  }
  li + li {
    border-top: 1px solid var(--border-subtle);
  }
  button {
    width: 100%;
    min-height: var(--hit-target);
    padding: 0.5rem 0.9rem;
    display: flex;
    justify-content: space-between;
    align-items: center;
    flex-wrap: wrap;
    gap: 0.2rem 0.9rem;
    text-align: start;
  }
  .who {
    display: flex;
    align-items: center;
    gap: 0.6rem;
    min-width: 0;
    flex: 1 1 14rem;
  }
  .drawing {
    position: relative;
    flex: none;
    width: 1.9rem;
    aspect-ratio: 176 / 208;
  }
  .cover {
    flex: none;
    width: 1.9rem;
    height: 2.9rem;
    object-fit: cover;
    border: 1px solid var(--border-subtle);
    border-radius: 0.3rem;
    background: var(--bg-surface-raised);
  }
  .title {
    display: grid;
    min-width: 0;
    overflow-wrap: anywhere;
  }
  .player {
    color: var(--text-secondary);
    font-size: var(--font-size-min);
  }
  button:hover {
    background: var(--bg-surface-raised);
  }
  /* Right-aligned even when a narrow screen wraps it under the title. */
  .time {
    margin-inline-start: auto;
    text-align: end;
    color: var(--text-secondary);
    font-variant-numeric: tabular-nums;
  }
  small {
    margin-inline-start: 0.35rem;
    color: var(--text-primary);
  }
</style>
