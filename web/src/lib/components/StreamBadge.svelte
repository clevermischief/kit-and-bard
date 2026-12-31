<script lang="ts">
  // The playing stream on a player card: how long it has streamed, the time left on the
  // player's sleep timer (where a stream limit puts it), and a warning when the server's check
  // says the stream is down. Compact shows just the icon for the collapsed phone row.
  import type { PlayerView, StreamStatus } from "../api/types.gen";
  import { cardRuntime } from "../card-detail";
  import { sleepLeft } from "../player-presentation";
  import { sessionRate } from "../player-session";
  import { checkStream, streamElapsed } from "../streams";
  import { m } from "../paraglide/messages.js";
  import Icon from "./Icon.svelte";

  let { player, compact = false }: { player: PlayerView; compact?: boolean } = $props();
  let now = $state(Date.now());
  let status = $state<StreamStatus | null>(null);
  let key = $derived(
    player.connection === "online" &&
      player.stream &&
      player.active_card_id &&
      player.active_chapter_key &&
      player.active_track_key
      ? ([player.active_card_id, player.active_chapter_key, player.active_track_key] as const)
      : null,
  );
  let down = $derived(status !== null && status.status !== "up");
  let played = $derived(streamElapsed(player.streaming_since, now));
  let left = $derived(sleepLeft(player, now));

  // SessionProgress shows both clocks next to the controls. Keep the stream status here.
  let session = $derived(player.session);

  $effect(() => {
    if (!player.stream || compact) return;
    const timer = setInterval(() => {
      now = Date.now();
    }, 1000);
    return () => clearInterval(timer);
  });
  $effect(() => {
    const current = key;
    status = null;
    if (!current) return;
    const controller = new AbortController();
    checkStream(current[0], current[1], current[2], false, controller.signal)
      .then((value) => {
        status = value;
      })
      .catch(() => {
        /* Unchecked: no warning. */
      });
    return () => controller.abort();
  });
</script>

{#if player.connection === "online" && player.stream}
  {#if compact}
    <span class="compact" class:down title={down ? m.player_stream_down() : m.player_streaming()}>
      <Icon name={down ? "alert" : "stream"} size="0.95rem" />
    </span>
  {:else}
    <p class="badge">
      <Icon name="stream" size="1rem" />
      {#if session}
        {#if !session.listener && session.rate === 1 && !session.paused}<span>
            {m.player_streaming()}
          </span>{/if}
        {#if session.listener}<span>
            {m.player_session_for({ listener: session.listener })}
          </span>{/if}
        {#if session.rate !== 1}<span>
            {m.player_session_rate({ rate: sessionRate(session) })}
          </span>{/if}
        {#if session.paused}<span>{m.player_session_paused()}</span>{/if}
      {:else}
        <span>
          {played === null
            ? m.player_streaming()
            : m.player_streaming_elapsed({ time: cardRuntime(played) })}
        </span>
      {/if}
      {#if left !== null}<span class="left">
          <Icon name="timer" size="1rem" />{m.player_stream_left({ time: cardRuntime(left) })}
        </span>{/if}
    </p>
    {#if down}<p class="warning" role="status">
        <Icon name="alert" size="1rem" />{m.player_stream_down()}
      </p>{/if}
  {/if}
{/if}

<style>
  .badge,
  .warning {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.25rem 0.6rem;
    margin-top: 0.3rem;
    font-size: 0.85rem;
    font-variant-numeric: tabular-nums;
  }
  .badge {
    color: var(--text-secondary);
  }
  .left {
    display: inline-flex;
    align-items: center;
    gap: 0.3rem;
    color: var(--text-primary);
    font-weight: 600;
  }
  .warning {
    color: var(--status-error);
    font-weight: 600;
  }
  .compact {
    display: inline-flex;
    vertical-align: -0.15rem;
    margin-inline-start: 0.3rem;
    color: var(--text-secondary);
  }
  .compact.down {
    color: var(--status-error);
  }
</style>
