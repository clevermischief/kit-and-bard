<script lang="ts">
  // The chosen player's card, its big buttons with the track's time, and the card's chapters.
  // Only the buttons the parent switched on are shown; each is enabled by the player
  // page's own rules, and none works outside opening hours. Volume is the player
  // page's meter, with the day or night limit shown.
  import type { HeraldCommand, HeraldPlayer } from "../api/types.gen";
  import { dayNightState } from "../day-night";
  import { playerFacts, projectedPosition, type JukeboxClient } from "../jukebox-client";
  import { trackClock } from "../jukebox-remote";
  import { controlEnabled, type ControlAction } from "../player-controls";
  import { m } from "../paraglide/messages.js";
  import DayNightLine from "./DayNightLine.svelte";
  import JukeboxChapters from "./JukeboxChapters.svelte";
  import JukeboxNowPlaying from "./JukeboxNowPlaying.svelte";
  import { remoteKeys } from "./jukebox-remote-keys";
  import Icon from "./Icon.svelte";
  import VolumeMeter from "./VolumeMeter.svelte";

  // tall: the cards are put away, so the remote fills the screen and the chapter list with it.
  // stacked: the page is in columns, so everything stands in one column, chapters last.
  let {
    player,
    controls,
    now,
    open,
    busy,
    client,
    tall = false,
    stacked = false,
    onpress,
  }: {
    player: HeraldPlayer;
    controls: Set<string>;
    now: number;
    open: boolean;
    busy: string;
    client: JukeboxClient;
    tall?: boolean;
    stacked?: boolean;
    onpress: (key: string, request: HeraldCommand) => void;
  } = $props();

  let facts = $derived(playerFacts(player));
  let playing = $derived(player.playback === "playing");
  // A card counts until the player says it stopped: a quiet player's state can read unknown
  // for a moment, and its buttons still work then.
  let hasCard = $derived(player.card_id !== "" && player.playback !== "stopped");
  let position = $derived(projectedPosition(player, now));
  let progress = $derived(
    hasCard && position !== null && player.duration
      ? Math.min(100, (position / player.duration) * 100)
      : null,
  );
  let chaptering = $derived(player.online && hasCard && controls.has("chapter"));
  let dayNight = $derived(dayNightState(facts));

  function allowed(action: ControlAction): boolean {
    return open && busy === "" && controlEnabled(facts, action);
  }

  let keys = $derived(remoteKeys(playing, controls));
</script>

<section
  class="remote"
  class:chaptering
  class:tall
  class:stacked
  aria-label={m.jukebox_page_now_playing({ name: player.name })}
>
  <JukeboxNowPlaying
    {player}
    {hasCard}
    {playing}
    canPlay={controls.has("play")}
    {chaptering}
    {tall}
    {stacked}
  />
  {#if player.online && (keys.length > 0 || controls.has("volume"))}
    <div class="keys">
      {#each keys as k (k.key)}
        <button
          type="button"
          class:big={k.big}
          aria-label={k.label}
          disabled={!allowed(k.rule)}
          class:sending={busy === k.key}
          onclick={() => onpress(k.key, k.request)}
        >
          <Icon name={k.icon} size={k.big ? "2.6rem" : "1.9rem"} />
        </button>
      {/each}
    </div>
    {#if progress !== null && position !== null && player.duration}
      <div class="time">
        <span>{trackClock(position)}</span>
        <span class="progress" aria-hidden="true"><span style={`width:${progress}%`}></span></span>
        <span>{trackClock(player.duration)}</span>
      </div>
    {/if}
    {#if controls.has("volume")}
      <div class="volume">
        <button
          type="button"
          aria-label={m.jukebox_action_volume_down()}
          disabled={!allowed("volume_down")}
          class:sending={busy === "volume_down"}
          onclick={() => onpress("volume_down", { action: "volume_down" })}
        >
          <Icon name="minus" size="1.7rem" />
        </button>
        <div class="meter"><VolumeMeter player={facts} /></div>
        <button
          type="button"
          aria-label={m.jukebox_action_volume_up()}
          disabled={!allowed("volume_up")}
          class:sending={busy === "volume_up"}
          onclick={() => onpress("volume_up", { action: "volume_up" })}
        >
          <Icon name="plus" size="1.7rem" />
        </button>
      </div>
      {#if dayNight}<div class="day-night"><DayNightLine info={dayNight} /></div>{/if}
    {/if}
  {/if}
  {#if chaptering}
    <div class="chapters">
      <JukeboxChapters
        card={player.card_id}
        playing={player.chapter_key}
        {client}
        enabled={open && busy === ""}
        onplay={(chapter) =>
          onpress(`chapter-${chapter}`, {
            action: "play",
            card_id: player.card_id,
            chapter_key: chapter,
          })}
      />
    </div>
  {/if}
</section>

<style>
  /* Areas: the card, its buttons with the time and volume, then its chapters. */
  .remote {
    display: grid;
    grid-template-areas: "now" "keys" "time" "volume" "day-night" "chapters";
    gap: 0.6rem;
    padding: 0.75rem 1rem;
    border-radius: var(--radius-lg);
    background: var(--bg-surface);
    border: 1px solid var(--border-subtle);
  }
  .keys {
    grid-area: keys;
    display: flex;
    justify-content: center;
    align-items: center;
    gap: 0.5rem;
  }
  .time {
    grid-area: time;
    display: grid;
    grid-template-columns: auto 1fr auto;
    align-items: center;
    gap: 0.6rem;
    font-size: 0.9rem;
    font-weight: 600;
    font-variant-numeric: tabular-nums;
    color: var(--text-secondary);
  }
  .progress {
    display: block;
    height: 0.5rem;
    border-radius: 999px;
    background: var(--bg-surface-raised);
    overflow: hidden;
  }
  .progress > span {
    display: block;
    height: 100%;
    background: var(--accent-kit);
    border-radius: inherit;
    transition: width 1s linear;
  }
  .volume {
    grid-area: volume;
    display: grid;
    grid-template-columns: auto 1fr auto;
    align-items: center;
    gap: 0.75rem;
    min-width: 0;
  }
  .meter {
    display: flex;
    min-width: 0;
  }
  .day-night {
    grid-area: day-night;
    min-width: 0;
  }
  .chapters {
    grid-area: chapters;
    min-width: 0;
    min-height: 0;
    height: 6rem;
  }
  button {
    display: grid;
    place-items: center;
    width: 3.1rem;
    height: 3.1rem;
    flex: none;
    border-radius: 50%;
    border: 0;
    background: var(--bg-surface-raised);
    color: var(--text-primary);
    cursor: pointer;
    touch-action: manipulation;
    transition: transform 0.1s;
  }
  button.big {
    width: 4.25rem;
    height: 4.25rem;
    background: var(--accent-kit);
    color: var(--text-on-accent);
  }
  button:active:not(:disabled) {
    transform: scale(0.92);
  }
  button:disabled {
    opacity: 0.35;
    cursor: default;
  }
  button.sending {
    opacity: 0.7;
  }
  button:focus-visible {
    outline: 3px solid var(--accent-bard);
    outline-offset: 2px;
  }
  /* On a phone the remote stays short: a small cover, smaller buttons, and one row of
     chapters showing the playing one, which a child can scroll. */
  @media (max-width: 40rem) {
    .remote {
      gap: 0.45rem;
      padding: 0.6rem 0.75rem;
    }
    button {
      width: 2.9rem;
      height: 2.9rem;
    }
    button.big {
      width: 3.6rem;
      height: 3.6rem;
    }
    .keys {
      gap: 0.4rem;
    }
    .chapters {
      height: 2.75rem;
    }
  }
  /* A tablet held upright: the card and its buttons on the left, the chapters beside them. */
  @media (min-width: 40.01rem) {
    .remote.chaptering {
      grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
      grid-template-areas: "now chapters" "keys chapters" "time chapters" "volume chapters" "day-night chapters";
      column-gap: 1.25rem;
    }
    .remote.chaptering .chapters {
      align-self: stretch;
      height: 0;
      min-height: max(100%, 5.75rem);
    }
  }
  /* A wide screen: the card, then its buttons, time and volume, then its chapters. */
  @media (min-width: 60rem) {
    .remote {
      grid-template-columns: minmax(12rem, 1fr) minmax(17rem, auto) minmax(0, 1fr);
      grid-template-areas: "now keys ." "now time ." "now volume ." "now day-night .";
      column-gap: 1.25rem;
      row-gap: 0.35rem;
      align-items: center;
    }
    .remote.chaptering {
      grid-template-columns: minmax(12rem, 1fr) minmax(17rem, auto) minmax(14rem, 1.15fr);
      grid-template-areas: "now keys chapters" "now time chapters" "now volume chapters" "now day-night chapters";
    }
  }
  /* The cards put away: the remote takes the screen, its buttons centred beside a long list. */
  .remote.tall {
    flex: 1 1 0;
    min-height: 0;
    grid-template-rows: repeat(5, auto) minmax(0, 1fr);
  }
  .remote.tall .chapters {
    height: auto;
    min-height: 0;
  }
  @media (min-width: 40.01rem) {
    .remote.tall.chaptering {
      grid-template-rows: minmax(0, 1fr) repeat(5, auto) minmax(0, 1fr);
      grid-template-areas: ". chapters" "now chapters" "keys chapters" "time chapters" "volume chapters" "day-night chapters" ". chapters";
    }
    .remote.tall.chaptering .chapters {
      height: auto;
      min-height: 0;
    }
  }
  @media (min-width: 60rem) {
    .remote.tall {
      grid-template-rows: minmax(0, 1fr) repeat(4, auto) minmax(0, 1fr);
      grid-template-areas: ". . ." "now keys ." "now time ." "now volume ." "now day-night ." ". . .";
    }
    .remote.tall.chaptering {
      grid-template-rows: minmax(0, 1fr) repeat(4, auto) minmax(0, 1fr);
      grid-template-areas: ". . chapters" "now keys chapters" "now time chapters" "now volume chapters" "now day-night chapters" ". . chapters";
    }
  }
  /* Columns: one column at any width, with the chapters taking what is left of the height. */
  .remote.stacked,
  .remote.stacked.chaptering {
    grid-template-columns: minmax(0, 1fr);
    grid-template-rows: repeat(5, auto) minmax(0, 1fr);
    align-items: stretch;
    grid-template-areas: "now" "keys" "time" "volume" "day-night" "chapters";
    row-gap: 0.6rem;
  }
  .remote.stacked.chaptering .chapters {
    height: auto;
    min-height: 0;
  }
  @media (prefers-reduced-motion: reduce) {
    button,
    .progress > span {
      transition: none;
    }
  }
</style>
