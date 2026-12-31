<script lang="ts">
  import { pathForActivity } from "../activity-route";
  import type { Entry } from "../api/types.gen";
  import { getHistory, historyQuery, localDate, playedTitle } from "../history";
  import { getSummary } from "../history-report";
  import { getPlayerPreferences } from "../player-preferences";
  import { chapterText } from "../player-presentation";
  import { momentText } from "../time-format";
  import { m } from "../paraglide/messages.js";
  import { getLocale } from "../paraglide/runtime.js";
  import Button from "./Button.svelte";

  // What this player played lately, on its page: today's observed listening and the
  // newest five entries of the last 30 days, with Activity filtered to it for the rest. A
  // paused History says so. Hidden players never reach this page's live view.
  let { id }: { id: string } = $props();
  let entries = $state<Entry[]>([]);
  let today = $state<number | null>(null);
  let paused = $state(false);
  let loading = $state(false);
  let failed = $state(false);
  let attempt = $state(0);
  const numbers = new Intl.NumberFormat(getLocale(), { maximumFractionDigits: 0 });

  $effect(() => {
    void attempt;
    const player = id,
      controller = new AbortController();
    let stale = false;
    const timeout = setTimeout(() => controller.abort(), 15000);
    const now = new Date(),
      monthAgo = new Date(now.getFullYear(), now.getMonth(), now.getDate() - 29);
    loading = true;
    failed = false;
    Promise.all([
      getSummary(historyQuery(localDate(now), localDate(now), player), controller.signal),
      getHistory(historyQuery(localDate(monthAgo), localDate(now), player), controller.signal),
      getPlayerPreferences().catch(() => null),
    ])
      .then(([summary, page, prefs]) => {
        if (stale) return;
        today = summary.milliseconds;
        entries = page.entries.filter((entry) => entry.player_id === player).slice(0, 5);
        paused = prefs?.players.find((p) => p.id === player)?.history_paused ?? false;
      })
      .catch(() => {
        if (!stale) failed = true;
      })
      .finally(() => {
        clearTimeout(timeout);
        if (!stale) loading = false;
      });
    return () => {
      stale = true;
      clearTimeout(timeout);
      controller.abort();
    };
  });

  function played(entry: Entry): string {
    return playedTitle(entry.chapter_title, entry.track_title) || chapterText(entry.chapter_label);
  }
</script>

<section class="listening" aria-labelledby="player-listening-heading">
  <h3 id="player-listening-heading">{m.player_page_listening()}</h3>
  {#if paused}<p class="note">{m.player_page_history_paused()}</p>{/if}
  {#if loading && today === null}<p role="status" class="muted">{m.history_loading()}</p>
  {:else if failed}<div class="failed">
      <p>{m.player_page_listening_failed()}</p>
      <Button variant="quiet" icon="refresh" label={m.conn_try_again()} onclick={() => attempt++} />
    </div>
  {:else}
    {#if today !== null}<p class="today">
        {m.player_page_listened_today({ minutes: numbers.format(today / 60000) })}
      </p>{/if}
    {#if entries.length === 0}<p class="muted">{m.player_page_listening_none()}</p>
    {:else}
      <ul>
        {#each entries as entry (entry.id)}
          <li>
            <time datetime={new Date(entry.started_at).toISOString()}>
              {momentText(entry.started_at, Date.now())}
            </time>
            <span class="what">
              <strong>{entry.card_title || entry.card_id}</strong>{#if played(entry)}<span>
                  {played(entry)}
                </span>{/if}
            </span>
          </li>
        {/each}
      </ul>
    {/if}
  {/if}
  <a class="more" href={pathForActivity({ view: "listening", player: id })}>
    {m.player_page_all_listening()}
  </a>
</section>

<style>
  .listening {
    display: grid;
    gap: 0.6rem;
  }
  h3 {
    font-weight: 650;
  }
  .note {
    padding: 0.5rem 0.75rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
    font-size: 0.875rem;
  }
  .muted {
    color: var(--text-secondary);
    font-size: 0.875rem;
  }
  .today {
    font-weight: 600;
  }
  .failed {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.5rem;
    font-size: 0.9rem;
  }
  ul {
    display: grid;
  }
  li {
    display: grid;
    grid-template-columns: 6.5rem minmax(0, 1fr);
    gap: 0.75rem;
    padding-block: 0.5rem;
    border-top: 1px solid var(--border-subtle);
    font-size: 0.9rem;
  }
  li:first-child {
    border-top: 0;
  }
  time {
    color: var(--text-secondary);
    font-size: 0.85rem;
    font-variant-numeric: tabular-nums;
  }
  .what {
    display: grid;
    min-width: 0;
    overflow-wrap: anywhere;
  }
  .what span {
    color: var(--text-secondary);
    font-size: 0.85rem;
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
