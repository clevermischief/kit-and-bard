<script lang="ts">
  import { onMount } from "svelte";
  import type { PlayerView } from "../api/types.gen";
  import { sessionLost, sleepLeft } from "../player-presentation";
  import { shellPaint } from "../player-colours";
  import { PlayerReplay } from "../player-replay.svelte";
  import { PlayerCommander } from "../player-commander.svelte";
  import { m } from "../paraglide/messages.js";
  import { pathForPlayer } from "../navigation";
  import PlayerControls from "./PlayerControls.svelte";
  import PlayerArt from "./PlayerArt.svelte";
  import PlayingCard from "./PlayingCard.svelte";
  import VolumeMeter from "./VolumeMeter.svelte";
  import HeadphoneStatus from "./HeadphoneStatus.svelte";
  import PlayerQuickLaunch from "./PlayerQuickLaunch.svelte";
  import PlayerPrimaryPlayback from "./PlayerPrimaryPlayback.svelte";
  import PlayerReplayFeedback from "./PlayerReplayFeedback.svelte";
  import CommandFeedback from "./CommandFeedback.svelte";
  import Icon from "./Icon.svelte";
  import RoutineToday from "./RoutineToday.svelte";
  import PlayerProgress from "./PlayerProgress.svelte";
  import PlayerTileHeading from "./PlayerTileHeading.svelte";

  let {
    player,
    readOnly = false,
    visiblePlayers = [],
    routineChanges = 0,
  }: {
    player: PlayerView;
    readOnly?: boolean;
    visiblePlayers?: string[];
    routineChanges?: number;
  } = $props();
  let expanded = $state(false);
  let mobile = $state(false);
  onMount(() => {
    const media = window.matchMedia("(max-width: 639px)");
    const update = () => (mobile = media.matches);
    update();
    media.addEventListener("change", update);
    return () => media.removeEventListener("change", update);
  });
  const commander = new PlayerCommander(() => player);
  const replay = new PlayerReplay(
    () => player,
    () => readOnly,
  );
  let online = $derived(player.connection === "online");
  let playing = $derived(online && player.playback === "playing");
  const id = $props.id();
  let shell = $derived(shellPaint(player.shell_colour));
  const toggle = () => {
    if (mobile) expanded = !expanded;
  };
  let sleeping = $derived(online && player.sleep_timer_active === true);
  let now = $state(Date.now());
  // Counts down between the player's reports, from the same reading as every other place.
  $effect(() => {
    if (player.sleep_timer_active !== true) return;
    const timer = setInterval(() => {
      now = Date.now();
    }, 1000);
    return () => clearInterval(timer);
  });
  let sleepSeconds = $derived(sleepLeft(player, now));
  let sleepMinutes = $derived(sleepSeconds === null ? null : Math.ceil(sleepSeconds / 60));
  let sleepLabel = $derived(
    sleepMinutes === null ? m.sleep_badge_on() : m.sleep_badge_label({ minutes: sleepMinutes }),
  );
</script>

<article
  aria-label={player.name || m.player_unnamed()}
  class="player-tile"
  class:expanded
  class:playing
  style={`--player-shell:${shell};--player-strip:color-mix(in srgb, ${shell} var(--shell-strength, 100%), black)`}
>
  <div class="tile-head">
    <!-- The phone thumbnail opens card details. The name, story and state expand the player. -->
    {#if mobile}
      <div class="thumb" class:sleeping>
        <PlayingCard {player} small />
        {#if sleeping}<span class="thumb-timer"><Icon name="timer" size="0.85rem" /></span>{/if}
      </div>
    {/if}
    <PlayerTileHeading
      {player}
      {readOnly}
      {mobile}
      {expanded}
      {online}
      {playing}
      {sleeping}
      {sleepLabel}
      bodyId={id + "-body"}
      ontoggle={toggle}
    />
    {#if mobile && !expanded && !readOnly}
      <PlayerPrimaryPlayback {player} {commander} {replay} compact />
    {/if}
  </div>
  {#if mobile && !expanded && !readOnly}
    <div class="collapsed-actions">
      {#if online && !replay.card && player.playback !== "playing" && player.playback !== "paused"}
        <PlayerQuickLaunch {player} {visiblePlayers} />
      {/if}
      <PlayerReplayFeedback {replay} />
      <CommandFeedback {commander} />
    </div>
  {/if}
  <div id={id + "-body"} class="player-body">
    <PlayerArt {player} compact />
    {#if online}<PlayerProgress {player} {playing} />{/if}
    {#if !readOnly}
      <PlayerControls {player} {commander} {replay} />
      <div class="actions">
        <PlayerQuickLaunch {player} {visiblePlayers} />
        <!-- Everything else about this player, on its own page. -->
        <a
          class="more-button"
          href={pathForPlayer(player.id)}
          aria-label={m.player_page_open({ name: player.name || m.player_unnamed() })}
        >
          <Icon name="more" /><span>{m.player_page_link()}</span>
        </a>
      </div>
      <RoutineToday player={player.id} refresh={routineChanges} />
    {:else}<div class="readonly-volume">
        <span>{m.player_volume()}</span><VolumeMeter {player} />
      </div>
      <HeadphoneStatus {player} />{/if}
    {#if !online && player.observed_at > 0}<p class="historical">
        {sessionLost(player) ? m.player_historical_lost() : m.player_historical()}
      </p>{/if}
  </div>
</article>

<style>
  .player-tile {
    min-width: 0;
    align-self: start;
    border: 1px solid var(--border-subtle);
    border-top: 5px solid var(--player-strip);
    border-radius: var(--radius-lg);
    background: var(--bg-surface);
    box-shadow: var(--shadow-raised);
    overflow: hidden;
  }
  .tile-head {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    padding: 0.85rem 1.1rem 0;
  }
  .thumb {
    display: none;
  }
  .player-body {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: 1rem;
    padding: 0 1.1rem 1.1rem;
  }
  .actions {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto;
    gap: 0.5rem;
  }
  .more-button {
    display: inline-flex;
    align-items: center;
    gap: 0.4rem;
    min-height: var(--hit-target);
    padding: 0.5rem 0.9rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
    color: var(--text-primary);
    font-size: 0.875rem;
    font-weight: 550;
  }
  .readonly-volume {
    display: flex;
    align-items: center;
    gap: 0.75rem;
    font-size: 0.85rem;
  }
  .historical {
    font-size: 0.8rem;
    color: var(--text-secondary);
  }
  @media (max-width: 639px) {
    .player-tile {
      border-top-width: 0;
      border-inline-start: 5px solid var(--player-strip);
      border-radius: var(--radius-md);
    }
    .tile-head {
      padding: 0.7rem 0.75rem 0.7rem 0.8rem;
      gap: 0.6rem;
    }
    .thumb {
      display: grid;
      place-items: center;
      width: var(--hit-target);
      height: 4rem;
      flex: none;
      border-radius: 0.4rem;
      background: var(--bg-surface-raised);
      color: var(--text-secondary);
      position: relative;
    }
    .thumb.sleeping {
      outline: 2px solid var(--accent-bard);
      outline-offset: 2px;
    }
    .thumb-timer {
      position: absolute;
      inset-block-end: -0.45rem;
      inset-inline-start: -0.55rem;
      display: grid;
      place-items: center;
      width: 1.4rem;
      height: 1.4rem;
      border: 1px solid var(--accent-bard);
      border-radius: 50%;
      background: color-mix(in srgb, var(--accent-bard) 16%, var(--bg-surface));
      color: var(--accent-bard);
      box-shadow: var(--shadow-raised);
    }
    .collapsed-actions {
      padding-inline: 0.8rem;
    }
    .collapsed-actions > :global(.quick-launch) {
      margin-bottom: 0.7rem;
    }
    .player-body {
      display: none;
      padding-inline: 0.9rem;
    }
    .expanded .player-body {
      display: grid;
    }
    /* Controls before the illustration, so they sit within the first screen. */
    .player-body > :global(.art) {
      order: 5;
      padding-top: 0.5rem;
      border-top: 1px solid var(--border-subtle);
    }
    .actions {
      order: 4;
    }
  }
</style>
