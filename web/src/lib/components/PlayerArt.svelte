<script lang="ts">
  import type { PlayerView } from "../api/types.gen";
  import { displayedCard } from "../players";
  import { chapterText, sleepLeft } from "../player-presentation";
  import { m } from "../paraglide/messages.js";
  import PlayerIllustration from "./PlayerIllustration.svelte";
  import PlayingCard from "./PlayingCard.svelte";
  import Icon from "./Icon.svelte";
  import PixelIcon from "./PixelIcon.svelte";
  import StreamBadge from "./StreamBadge.svelte";

  // The player drawn with the card it is playing to its right, and what is playing below. Shared
  // by the tile and the player's own page. compact leaves out on a phone what the tile's
  // row above already shows: the title, the chapter and the timer pill.
  let { player, compact = false }: { player: PlayerView; compact?: boolean } = $props();
  let card = $derived(displayedCard(player));
  let online = $derived(player.connection === "online");
  let icon = $derived(online ? player.icon_url : "");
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

  function cardLabel(kind: string): string {
    if (kind === "physical") return m.player_card_physical();
    if (kind === "remote") return m.player_card_remote();
    if (kind === "alarm") return m.player_card_alarm();
    if (kind === "playing") return m.player_playing();
    if (kind === "last") return m.player_card_last();
    return m.player_card_unknown();
  }
</script>

<div class="art" class:compact>
  <div class="stage">
    <div class="device">
      <PlayerIllustration {player} />
      <!-- Seen at a glance: a sleep timer is running. -->
      {#if sleeping}<span class="sleep-badge" aria-hidden="true" title={sleepLabel}>
          <Icon name="timer" size="0.95rem" />{sleepMinutes === null
            ? m.sleep_active()
            : m.sleep_badge_minutes({ minutes: sleepMinutes })}
        </span>{/if}
    </div>
    <PlayingCard {player} />
  </div>
  <div class="story-copy">
    <p class="eyebrow">{cardLabel(card.kind)}</p>
    <p class="story-title">{card.title || m.player_no_card_details()}</p>
    {#if online && card.kind !== "last" && card.kind !== "unknown"}
      <!-- A connected service says which chapter its stream is really in. The sound plays on
           past a chapter's end, so this, not the card's own chapter, is what is being heard. -->
      {#if player.session?.part_title && player.session.part_position === null}
        <p class="chapter">
          {#if icon}<span class="chapter-icon"><PixelIcon src={icon} size={20} /></span>{/if}{player
            .session.part_title}
        </p>
      {:else if player.session?.part_position == null}
        {#if player.chapter_label}<p class="chapter">
            {#if icon}<span class="chapter-icon">
                <PixelIcon src={icon} size={20} />
              </span>{/if}{chapterText(player.chapter_label)}
          </p>{/if}
        {#if player.track_title || player.chapter_title}<p class="track-title">
            {player.track_title || player.chapter_title}
          </p>{/if}
      {/if}
      <StreamBadge {player} />
    {/if}
  </div>
</div>

<style>
  .art {
    display: grid;
    gap: 0.75rem;
  }
  .stage {
    display: flex;
    justify-content: center;
    align-items: flex-end;
    gap: 1rem;
    min-width: 0;
  }
  .stage :global(.illustration) {
    margin: 0.25rem 0 0.5rem;
    zoom: 0.7;
    flex: none;
  }
  /* The card's bottom lines up with the drawn player's: both bodies stand
     on y=198 of the 208-unit drawing (zoomed to 0.7, with a 0.5rem bottom margin); 5 units less
     leaves the card on the feet and shadow, which is where the eye puts the bottom. */
  .stage > :global(.cover) {
    margin-bottom: calc(0.7 * (0.5rem + 5px));
  }
  .device {
    position: relative;
  }
  .sleep-badge {
    position: absolute;
    top: 0.6rem;
    inset-inline-start: -0.4rem;
    display: inline-flex;
    align-items: center;
    gap: 0.3rem;
    padding: 0.15rem 0.55rem;
    border: 1px solid var(--accent-bard);
    border-radius: 999px;
    background: color-mix(in srgb, var(--accent-bard) 16%, var(--bg-surface));
    color: var(--text-primary);
    font-size: 0.8rem;
    font-weight: 650;
    font-variant-numeric: tabular-nums;
    white-space: nowrap;
    box-shadow: var(--shadow-raised);
  }
  .sleep-badge :global(svg) {
    color: var(--accent-bard);
  }
  .story-copy {
    display: grid;
    justify-items: center;
    text-align: center;
    min-width: 0;
  }
  .eyebrow {
    font-size: var(--font-size-min);
    text-transform: uppercase;
    letter-spacing: 0.08em;
    color: var(--text-secondary);
    margin-bottom: 0.25rem;
  }
  .story-title {
    font-weight: 650;
    font-size: 1.05rem;
    line-height: 1.3;
    overflow-wrap: break-word;
    hyphens: auto;
  }
  .chapter {
    display: flex;
    align-items: center;
    justify-content: center;
    color: var(--accent-kit);
    font-size: 0.8rem;
    margin-top: 0.3rem;
    font-weight: 600;
  }
  .chapter-icon {
    display: inline-flex;
    margin-inline-end: 0.35rem;
    vertical-align: -0.3rem;
  }
  .track-title {
    font-size: 0.85rem;
    color: var(--text-secondary);
    overflow-wrap: break-word;
    hyphens: auto;
  }
  @media (max-width: 639px) {
    /* The tile's row above already names the card and chapter, shows the cover and rings the
       thumbnail for a timer: only where the card came from, the track and stream state stay. */
    .compact .sleep-badge,
    .compact .story-title,
    .compact .chapter {
      display: none;
    }
  }
</style>
