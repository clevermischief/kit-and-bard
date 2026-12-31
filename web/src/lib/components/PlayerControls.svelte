<script lang="ts">
  import type { PlayerView } from "../api/types.gen";
  import type { PlayerCommander } from "../player-commander.svelte";
  import type { PlayerReplay } from "../player-replay.svelte";
  import PlayerPrimaryPlayback from "./PlayerPrimaryPlayback.svelte";
  import PlayerReplayFeedback from "./PlayerReplayFeedback.svelte";
  import type { ControlAction } from "../player-controls";
  import { displayedVolume, volumeLimitLabel } from "../player-presentation";
  import { dayNightState } from "../day-night";
  import { skipTarget } from "../player-navigation";
  import { m } from "../paraglide/messages.js";
  import ControlButton from "./ControlButton.svelte";
  import VolumeMeter from "./VolumeMeter.svelte";
  import HeadphoneStatus from "./HeadphoneStatus.svelte";
  import VolumePicker from "./VolumePicker.svelte";
  import DayNightLine from "./DayNightLine.svelte";
  import PlayerSleepChips from "./PlayerSleepChips.svelte";
  import CommandFeedback from "./CommandFeedback.svelte";
  import SessionTransport from "./SessionTransport.svelte";
  import SessionSpeed from "./SessionSpeed.svelte";
  import { SessionCommander, serviceTransport } from "../session-controls.svelte";

  // The everyday controls, largest first: play/pause, volume, sleep timer. Everything else is in
  // the More sheet so a phone card stays short.
  let {
    player,
    commander,
    replay,
  }: { player: PlayerView; commander: PlayerCommander; replay: PlayerReplay } = $props();
  let online = $derived(player.connection === "online");
  let hasCard = $derived(player.active_card_id !== "" && player.playback !== "stopped");
  let dayNight = $derived(dayNightState(player));
  // Only before the first report of this connection: after that, commands are sent and tracked.
  let needsReport = $derived(
    player.can_refresh && player.volume_step === null && commander.failure !== "unresponsive",
  );

  // A connected service's title that takes commands moves at the service, not on the
  // player's track.
  const service = new SessionCommander(() => player);
  let serviceDriven = $derived(hasCard && serviceTransport(player));

  let picking = $state(false);
  let meterButton: HTMLButtonElement | undefined = $state();
  const busy = (action: ControlAction) => commander.isPending(action);
  const off = (action: ControlAction) => !commander.enabled(action);
  function skip(delta: number) {
    const seconds = skipTarget(player, delta, Date.now());
    if (seconds !== null) void commander.send("seek", { seconds });
  }
</script>

<div class="controls" role="group" aria-label={m.controls_heading()}>
  {#if online}
    {#snippet playPause()}
      <PlayerPrimaryPlayback {player} {commander} {replay} />
    {/snippet}
    {#if serviceDriven}
      <SessionTransport {player} commander={service}>{@render playPause()}</SessionTransport>
    {:else if hasCard || replay.card || player.can_control_playback}
      <div class="transport" class:continuing={player.playback === "paused"}>
        {#if hasCard}
          <ControlButton
            label={m.navigation_previous()}
            icon="previous"
            disabled={off("chapter_previous")}
            pending={busy("chapter_previous")}
            onactivate={() => void commander.send("chapter_previous")}
          />
          <ControlButton
            label={m.seek_back()}
            icon="back15"
            disabled={off("seek") || skipTarget(player, -15, 0) === null}
            onactivate={() => skip(-15)}
          />
        {/if}
        {@render playPause()}
        {#if hasCard}
          <ControlButton
            label={m.seek_forward()}
            icon="forward15"
            disabled={off("seek") || skipTarget(player, 15, 0) === null}
            pending={busy("seek")}
            onactivate={() => skip(15)}
          />
          <ControlButton
            label={m.navigation_next()}
            icon="next"
            disabled={off("chapter_next")}
            pending={busy("chapter_next")}
            onactivate={() => void commander.send("chapter_next")}
          />
        {/if}
      </div>
    {/if}
    <SessionSpeed {player} commander={service} />
    {#if player.playback === "unknown" && player.can_control_playback}
      <div class="unknown">
        <ControlButton
          label={m.controls_resume()}
          icon="play"
          text={m.controls_resume()}
          disabled={off("resume")}
          pending={busy("resume")}
          onactivate={() => void commander.send("resume")}
        />
      </div>
    {/if}
    <div class="volume-row">
      <ControlButton
        label={m.controls_volume_down()}
        icon="minus"
        disabled={off("volume_down")}
        pending={busy("volume_down")}
        onactivate={() => void commander.send("volume_down")}
      />
      <button
        type="button"
        class="meter-button"
        bind:this={meterButton}
        aria-haspopup="dialog"
        disabled={off("volume_set")}
        aria-label={[
          m.volume_picker_open({ step: displayedVolume(player) ?? "—" }),
          volumeLimitLabel(player),
        ]
          .filter(Boolean)
          .join(". ")}
        onclick={() => (picking = true)}
      >
        <VolumeMeter {player} />
      </button>
      <ControlButton
        label={m.controls_volume_up()}
        icon="plus"
        disabled={off("volume_up")}
        pending={busy("volume_up")}
        onactivate={() => void commander.send("volume_up")}
      />
    </div>
    <HeadphoneStatus {player} />
    {#if dayNight}<DayNightLine info={dayNight} />{/if}
    {#if needsReport}
      <div class="needs-report">
        <p>{m.controls_need_report()}</p>
        <ControlButton
          label={m.controls_refresh()}
          icon="refresh"
          text={m.controls_refresh()}
          disabled={commander.locked}
          pending={busy("refresh")}
          onactivate={() => void commander.send("refresh")}
        />
      </div>
    {/if}
    <PlayerSleepChips {player} {commander} />
  {:else}
    <VolumeMeter {player} />
  {/if}
  <PlayerReplayFeedback {replay} />
  <CommandFeedback {commander} />
</div>
{#if picking}<VolumePicker
    {player}
    {commander}
    onclose={() => {
      picking = false;
      meterButton?.focus();
    }}
  />{/if}

<style>
  .controls {
    position: relative;
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: 0.85rem;
    min-width: 0;
    container-type: inline-size;
  }
  .transport {
    display: flex;
    align-items: center;
    justify-content: center;
    gap: 10px;
  }
  .transport.continuing {
    flex-wrap: wrap;
  }
  .unknown {
    display: flex;
    justify-content: center;
  }
  .volume-row {
    display: flex;
    gap: 0.6rem;
    align-items: center;
  }
  .meter-button {
    display: flex;
    flex: 1;
    min-width: 0;
    min-height: var(--hit-target);
    align-items: center;
    padding: 0 0.25rem;
    border-radius: var(--radius-sm);
    color: inherit;
  }
  .meter-button:disabled {
    cursor: default;
  }
  .needs-report {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.5rem;
    font-size: 0.875rem;
    color: var(--text-secondary);
  }
  .needs-report p {
    flex: 1 1 12rem;
  }
  @media (max-width: 359px) {
    .transport {
      gap: 4px;
    }
  }
  /* A very narrow card (a small phone with extra large text): five equal buttons still fit. */
  @container (max-width: 258px) {
    .transport,
    .volume-row {
      gap: 4px;
    }
    .transport :global(.control-button.large) {
      width: var(--hit-target);
      height: var(--hit-target);
      min-width: 0;
      min-height: 0;
    }
  }
</style>
