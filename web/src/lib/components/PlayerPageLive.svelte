<script lang="ts">
  import type { PlayerView } from "../api/types.gen";
  import { PlayerReplay } from "../player-replay.svelte";
  import { PlayerCommander } from "../player-commander.svelte";
  import { playerState, sessionLost } from "../player-presentation";
  import { shellPaint } from "../player-colours";
  import { m } from "../paraglide/messages.js";
  import PlayerArt from "./PlayerArt.svelte";
  import PlayerProgress from "./PlayerProgress.svelte";
  import PlayerControls from "./PlayerControls.svelte";
  import PlayerQuickLaunch from "./PlayerQuickLaunch.svelte";
  import PlayerMoreControls from "./PlayerMoreControls.svelte";
  import PlayerToday from "./PlayerToday.svelte";
  import PlayerBattery from "./PlayerBattery.svelte";
  import PlayerListening from "./PlayerListening.svelte";
  import PlayerPageSettings from "./PlayerPageSettings.svelte";
  import PlayerDetails from "./PlayerDetails.svelte";
  import PlayerCommands from "./PlayerCommands.svelte";
  import BatteryGauge from "./BatteryGauge.svelte";
  import VolumeMeter from "./VolumeMeter.svelte";
  import HeadphoneStatus from "./HeadphoneStatus.svelte";

  // Everything about one player that the household can see: what it is doing with the
  // tile's own controls, the rarer controls, today's routines, battery, listening, its settings
  // and details. Sample players are read only and show what they are playing and their details.
  let {
    player,
    players,
    readOnly = false,
    routineChanges = 0,
  }: {
    player: PlayerView;
    players: PlayerView[];
    readOnly?: boolean;
    routineChanges?: number;
  } = $props();
  const commander = new PlayerCommander(() => player);
  const replay = new PlayerReplay(
    () => player,
    () => readOnly,
  );
  let online = $derived(player.connection === "online");
  let playing = $derived(online && player.playback === "playing");
  let playerID = $derived(player.id);
  let batteryState = $derived(
    `${player.connection}/${playing}/${player.battery}/${player.charging}`,
  );
  let shell = $derived(shellPaint(player.shell_colour));
  let name = $derived(player.name || m.player_unnamed());
</script>

<article
  class="player-page"
  aria-labelledby="player-page-heading"
  style={`--player-shell:${shell};--player-strip:color-mix(in srgb, ${shell} var(--shell-strength, 100%), black)`}
>
  <header class="head">
    <span class="shell-dot" aria-hidden="true"></span>
    <div class="title">
      <h2 id="player-page-heading">{name}</h2>
      <p class="state">
        <i class:online class:playing class:lost={sessionLost(player)} aria-hidden="true"
        ></i>{playerState(player)}
      </p>
    </div>
    <BatteryGauge battery={player.battery} charging={player.charging} />
  </header>
  <!-- One column on a phone, in the order below. On a wide screen: what is playing and the rarer
       controls on the left; today, battery and listening on the right; settings and details
       underneath. A slot whose section has nothing to show is left out. -->
  <div class="layout" class:solo={readOnly}>
    <div class="column main">
      <section class="slot now" aria-label={m.player_page_now()}>
        <PlayerArt {player} />
        {#if online}<PlayerProgress {player} {playing} />{/if}
        {#if readOnly}<div class="readonly-volume">
            <span>{m.player_volume()}</span><VolumeMeter {player} />
          </div>
          <HeadphoneStatus {player} />
        {:else}
          <PlayerControls {player} {commander} {replay} />
          <PlayerQuickLaunch {player} visiblePlayers={players.map((p) => p.id)} />
        {/if}
        {#if !online && player.observed_at > 0}<p class="historical">
            {sessionLost(player) ? m.player_historical_lost() : m.player_historical()}
          </p>{/if}
      </section>
      {#if !readOnly}<div class="slot more"><PlayerMoreControls {player} {commander} /></div>{/if}
    </div>
    {#if !readOnly}
      <div class="column side">
        <div class="slot today"><PlayerToday player={playerID} refresh={routineChanges} /></div>
        <div class="slot battery">
          {#key playerID}<PlayerBattery id={playerID} refresh={batteryState} />{/key}
        </div>
        <div class="slot listening"><PlayerListening id={playerID} /></div>
        <div class="slot commands"><PlayerCommands id={playerID} /></div>
      </div>
      <div class="slot settings"><PlayerPageSettings id={playerID} {players} /></div>
    {/if}
    <div class="slot details"><PlayerDetails {player} /></div>
  </div>
</article>

<style>
  .player-page {
    display: grid;
    gap: 1rem;
  }
  .head {
    display: flex;
    align-items: center;
    gap: 0.75rem;
    padding-bottom: 0.75rem;
    border-bottom: 5px solid var(--player-strip);
  }
  .shell-dot {
    width: 16px;
    height: 16px;
    flex: none;
    background: var(--player-strip);
    border: 1px solid var(--shell-outline);
    border-radius: 50%;
  }
  .title {
    flex: 1;
    min-width: 0;
  }
  h2 {
    font-family: var(--font-heading);
    font-size: 1.9rem;
    font-weight: 700;
    letter-spacing: -0.03em;
    line-height: 1.15;
    overflow-wrap: anywhere;
  }
  .state {
    display: flex;
    align-items: center;
    gap: 0.35rem;
    margin-top: 0.2rem;
    color: var(--text-secondary);
    font-size: 0.9rem;
  }
  .state i {
    width: 8px;
    height: 8px;
    background: var(--text-secondary);
    border-radius: 50%;
  }
  .state i.online {
    background: var(--status-ok);
  }
  .state i.lost {
    background: var(--status-warn);
  }
  .state i.playing {
    box-shadow: 0 0 0 3px color-mix(in srgb, var(--status-ok) 25%, transparent);
  }
  /* On a phone the columns step aside and the sections line up in reading order. */
  .layout {
    display: grid;
    gap: 1rem;
    grid-template-columns: minmax(0, 1fr);
  }
  .column {
    display: contents;
  }
  .now {
    order: 1;
  }
  .today {
    order: 2;
  }
  .battery {
    order: 3;
  }
  .listening {
    order: 4;
  }
  .more {
    order: 5;
  }
  .settings {
    order: 6;
  }
  .details {
    order: 7;
  }
  .slot {
    display: grid;
    gap: 1rem;
    align-content: start;
    min-width: 0;
    padding: 1.1rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-lg);
    background: var(--bg-surface);
    box-shadow: var(--shadow-raised);
  }
  .slot:empty {
    display: none;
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
  @media (min-width: 900px) {
    .layout {
      grid-template-columns: minmax(0, 3fr) minmax(0, 2fr);
      align-items: start;
    }
    .column {
      display: grid;
      gap: 1rem;
      align-content: start;
      min-width: 0;
    }
    .settings,
    .details {
      grid-column: 1 / -1;
    }
    /* A sample shows only what it plays and its details: side by side. */
    .solo .details {
      grid-column: 2;
      grid-row: 1;
    }
  }
  @media (max-width: 639px) {
    h2 {
      font-size: 1.5rem;
    }
    .slot {
      padding: 0.9rem;
      border-radius: var(--radius-md);
    }
  }
</style>
