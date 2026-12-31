<script lang="ts">
  import { onMount } from "svelte";
  import type { CardDetail, PlayerView, Session } from "../api/types.gen";
  import { playbackSourceLabel } from "../activity";
  import { placeText } from "../book-place";
  import { getCardDetail } from "../card-detail";
  import { playedTitle } from "../history";
  import { m } from "../paraglide/messages.js";
  import { dateTime } from "../time-format";
  import CardPlayback from "./CardPlayback.svelte";
  import PixelIcon from "./PixelIcon.svelte";
  import Sheet from "./Sheet.svelte";

  let {
    session,
    timezone,
    players,
    onclose,
  }: { session: Session; timezone: string; players: PlayerView[]; onclose: () => void } = $props();
  let entry = $derived(session.entries[0]);
  let newestFirst = $derived(
    session.entries
      .map((segment, index) => ({ segment, previous: session.entries[index - 1] }))
      .reverse(),
  );
  let detail = $state<CardDetail | null>(null);
  let loading = $state(false);
  let unavailable = $state(false);
  let times = $derived(dateTime({ timeStyle: "short", timeZone: timezone }));

  onMount(() => {
    const controller = new AbortController();
    if (!entry?.inspectable) return;
    loading = true;
    const timer = setTimeout(() => controller.abort(), 6000);
    void getCardDetail(entry.card_id, controller.signal)
      .then((value) => {
        detail = value;
      })
      .catch(() => {
        unavailable = true;
      })
      .finally(() => {
        loading = false;
        clearTimeout(timer);
      });
    return () => {
      clearTimeout(timer);
      controller.abort();
    };
  });
</script>

<Sheet title={entry?.card_title || entry?.card_id || m.nav_history()} {onclose}>
  <p>{entry?.player_name} · {playbackSourceLabel(session.source)}</p>
  {#if loading}<p role="status">{m.history_loading()}</p>{/if}
  {#if unavailable || !entry?.inspectable}<p>{m.activity_replay_unavailable()}</p>{/if}
  {#if detail}
    <CardPlayback
      {detail}
      {players}
      preferredPlayer={entry?.player_id || ""}
      playLabel={m.activity_play_again()}
    />
  {/if}
  <!-- Newest first. A resume or a gap comes between two chapters, so it
       sits below the chapter it led into. -->
  <ol class="steps">
    {#each newestFirst as { segment, previous } (segment.id)}
      <li>
        <div class="played">
          <time datetime={new Date(segment.started_at).toISOString()}>
            {times.format(segment.started_at)}
          </time>
          {#if segment.icon_url}<PixelIcon src={segment.icon_url} size={22} />{/if}
          <span>
            {playedTitle(segment.chapter_title, segment.track_title) || m.history_unknown_chapter()}
          </span>
        </div>
        {#if segment.book_place}
          {@const started = placeText(segment.book_place.start)}
          {@const ended = placeText(segment.book_place.end)}
          {#if started}<div class="note">{m.activity_book_started({ place: started })}</div>{/if}
          {#if ended && segment.book_place.end.at !== segment.book_place.start.at}<div class="note">
              {m.activity_book_ended({ place: ended })}
            </div>{/if}
        {/if}
        {#if segment.paused_at}<div class="note">
            {m.activity_paused_at({ time: times.format(segment.paused_at) })}
          </div>{/if}
        {#if segment.insertion_observed_at && (!previous || previous.insertion_observed_at !== segment.insertion_observed_at)}
          <div class="note">
            {m.activity_inserted_at({ time: times.format(segment.insertion_observed_at) })}
          </div>
        {/if}
      </li>
      {#if segment.resumed_at}
        <li class="marker">{m.activity_resumed_at({ time: times.format(segment.resumed_at) })}</li>
      {:else if previous && segment.started_at - previous.ended_at > 150000}
        <li class="marker">{m.activity_observation_gap()}</li>
      {/if}
    {/each}
  </ol>
</Sheet>

<style>
  p {
    margin-block: 0.5rem;
    color: var(--text-secondary);
  }
  .steps {
    list-style: none;
    padding: 0;
    display: grid;
    gap: 0.5rem;
  }
  .played {
    display: flex;
    align-items: center;
    gap: 0.45rem;
  }
  .played :global(.pixel-icon) {
    flex: none;
    border-radius: 3px;
    background: var(--icon-screen);
  }
  .note,
  .marker {
    color: var(--text-secondary);
    font-size: 0.875rem;
  }
  .note {
    padding-inline-start: calc(4.25rem + 0.45rem);
  }
  time {
    flex: none;
    min-width: 4.25rem;
    color: var(--text-secondary);
    font-variant-numeric: tabular-nums;
  }
</style>
