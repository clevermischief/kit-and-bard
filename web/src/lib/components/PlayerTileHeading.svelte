<script lang="ts">
  import type { PlayerView } from "../api/types.gen";
  import { m } from "../paraglide/messages.js";
  import {
    chapterText,
    displayedVolume,
    playerState,
    sessionLost,
    volumeLimitLabel,
  } from "../player-presentation";
  import { displayedCard } from "../players";
  import BatteryGauge from "./BatteryGauge.svelte";
  import HeadphoneStatus from "./HeadphoneStatus.svelte";
  import Icon from "./Icon.svelte";
  import PixelIcon from "./PixelIcon.svelte";
  import StreamBadge from "./StreamBadge.svelte";

  let {
    player,
    readOnly,
    mobile,
    expanded,
    online,
    playing,
    sleeping,
    sleepLabel,
    bodyId,
    ontoggle,
  }: {
    player: PlayerView;
    readOnly: boolean;
    mobile: boolean;
    expanded: boolean;
    online: boolean;
    playing: boolean;
    sleeping: boolean;
    sleepLabel: string;
    bodyId: string;
    ontoggle: () => void;
  } = $props();

  let card = $derived(displayedCard(player));
  let volume = $derived(displayedVolume(player));
  let limit = $derived(volumeLimitLabel(player));
  let icon = $derived(online ? player.icon_url : "");
</script>

<button
  class="player-heading"
  class:expanded
  tabindex={mobile ? 0 : -1}
  aria-expanded={mobile ? expanded : undefined}
  aria-controls={mobile ? bodyId : undefined}
  onclick={ontoggle}
>
  <span class="identity">
    <span class="shell-dot" aria-hidden="true"></span><span class="name">
      {player.name || m.player_unnamed()}
    </span>
  </span>
  <span class="head-battery">
    <BatteryGauge battery={player.battery} charging={player.charging} compact />
  </span>
  <span class="compact-story">
    {#if mobile && !expanded && card.kind === "last"}<small class="last-card">
        {m.player_card_last()}
      </small>{/if}
    {card.title || m.player_ready_story()}<StreamBadge {player} compact />
  </span>
  <!-- Its own line, under the card name. -->
  {#if online && (!expanded || player.session?.part_position == null) && (player.session?.part_title || player.chapter_label)}<span
      class="compact-chapter"
    >
      {#if icon}<span class="chapter-icon"><PixelIcon src={icon} size={20} /></span>{/if}{player
        .session?.part_title || chapterText(player.chapter_label)}
    </span>{/if}
  <span class="status-row">
    <span class="state">
      <i class:online class:playing class:lost={sessionLost(player)} aria-hidden="true"
      ></i>{playerState(player)}{#if sleeping}<span class="sr-only">{sleepLabel}</span>{/if}
    </span>
    {#if mobile && !expanded}<HeadphoneStatus {player} compact />{/if}
    <span class="row-meta">
      {#if online && (volume !== null || limit) && !readOnly}
        <span class="quick-volume">
          {#if player.day_mode !== null}<span
              class="mode"
              title={player.day_mode ? m.day_night_day() : m.day_night_night()}
            >
              <Icon name={player.day_mode ? "sun" : "moon"} size="1rem" /><span class="sr-only">
                {player.day_mode ? m.day_night_day() : m.day_night_night()}
              </span>
            </span>{/if}
          <Icon name="volume" size="1.1rem" />
          <span>
            {#if volume !== null}<span aria-hidden="true">{volume}<small>/16</small></span><span
                class="sr-only"
              >
                {m.volume_level({ step: volume })}
              </span>{/if}
            {#if limit}<small class="limit">{limit}</small>{/if}
          </span>
        </span>
      {/if}
      <span class="chevron" aria-hidden="true"><Icon name="chevron" /></span>
    </span>
  </span>
</button>

<style>
  .last-card {
    display: block;
    font-size: var(--font-size-min);
    color: var(--text-secondary);
  }
  .player-heading {
    flex: 1;
    min-width: 0;
    text-align: start;
    display: flex;
    align-items: center;
    justify-content: space-between;
    flex-wrap: wrap;
    gap: 0.25rem 0.5rem;
    padding-block: 0.25rem;
  }
  .identity {
    display: flex;
    flex: 1 1 auto;
    align-items: center;
    gap: 0.55rem;
    min-width: 0;
  }
  .shell-dot {
    width: 12px;
    height: 12px;
    background: var(--player-strip);
    border: 1px solid var(--shell-outline);
    border-radius: 50%;
    flex: none;
  }
  .name {
    font-family: var(--font-heading);
    font-size: 1.1rem;
    font-weight: 700;
    overflow-wrap: anywhere;
  }
  .status-row {
    display: contents;
  }
  .state {
    display: flex;
    align-items: center;
    gap: 0.35rem;
    color: var(--text-secondary);
    font-size: 0.8rem;
  }
  .state i {
    width: 7px;
    height: 7px;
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
  .compact-story,
  .compact-chapter,
  .row-meta {
    display: none;
  }
  /* The small gauge sits with the state on every screen: a full-width bar above the track bar
     read as a second progress bar. */
  .head-battery {
    display: flex;
    order: 1;
  }
  .chapter-icon {
    display: inline-flex;
    margin-inline-end: 0.35rem;
    vertical-align: -0.3rem;
  }
  @media (max-width: 639px) {
    /* Three lines beside the cover on a phone: the name with the
       battery, what is playing with room for its whole title, then the state and the volume.
       A chapter or track, with its icon, adds a fourth under the title. */
    .player-heading {
      cursor: pointer;
      display: grid;
      grid-template-columns: minmax(0, 1fr) auto;
      grid-template-areas: "identity battery" "story story" "chapter chapter" "status status";
      align-items: center;
      gap: 0.15rem 0.6rem;
      padding-block: 0;
    }
    .identity {
      grid-area: identity;
    }
    .head-battery {
      grid-area: battery;
    }
    /* Collapsed, the bar alone says enough and leaves the name room; a low level keeps its
       number, and opening the row shows it always. */
    .player-heading:not(.expanded) .head-battery :global(.reading:not(.low)) {
      display: none;
    }
    .status-row {
      grid-area: status;
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      gap: 0.15rem 0.45rem;
    }
    .state {
      white-space: nowrap;
      font-size: 0.875rem;
    }
    .name {
      font-size: 1.05rem;
      overflow: hidden;
      text-overflow: ellipsis;
      white-space: nowrap;
      overflow-wrap: normal;
    }
    .row-meta {
      margin-inline-start: auto;
      display: flex;
      align-items: center;
      justify-content: flex-end;
      gap: 0.5rem;
      color: var(--text-secondary);
    }
    .chevron {
      display: grid;
      place-items: center;
      transition: transform 150ms ease;
    }
    .expanded .chevron {
      transform: rotate(180deg);
    }
    .compact-story {
      display: block;
      grid-area: story;
      font-size: 0.95rem;
      font-weight: 550;
      white-space: nowrap;
      overflow: hidden;
      text-overflow: ellipsis;
    }
    .compact-chapter {
      display: block;
      grid-area: chapter;
      min-width: 0;
      color: var(--text-secondary);
      font-size: 0.875rem;
      white-space: nowrap;
      overflow: hidden;
      text-overflow: ellipsis;
    }
    .quick-volume {
      display: inline-flex;
      align-items: center;
      gap: 0.25rem;
      font-size: 0.9rem;
      font-weight: 650;
      font-variant-numeric: tabular-nums;
      color: var(--text-primary);
    }
    .quick-volume :global(svg) {
      color: var(--text-secondary);
    }
    .quick-volume .mode {
      display: inline-flex;
      margin-right: 0.3rem;
    }
    .quick-volume small {
      font-size: var(--font-size-min);
      font-weight: 400;
      color: var(--text-secondary);
    }
    .quick-volume .limit {
      display: block;
    }
    .expanded .quick-volume {
      display: none;
    } /* the meter below shows it */
  }
</style>
