<script lang="ts">
  import type { HeraldPlayer } from "../api/types.gen";
  import { m } from "../paraglide/messages.js";
  import Icon from "./Icon.svelte";

  let {
    player,
    hasCard,
    playing,
    canPlay,
    chaptering,
    tall,
    stacked,
  }: {
    player: HeraldPlayer;
    hasCard: boolean;
    playing: boolean;
    canPlay: boolean;
    chaptering: boolean;
    tall: boolean;
    stacked: boolean;
  } = $props();

  // Something the player started itself, such as a radio, has a title but no card.
  let other = $derived(
    !hasCard && (playing || player.playback === "paused")
      ? player.track_title || player.chapter_title
      : "",
  );
</script>

<div class="now" class:chaptering class:tall class:stacked>
  <div class="cover">
    {#if hasCard && player.cover}<img src={player.cover} alt="" />{:else}<Icon
        name={player.online ? "music" : "moon"}
        size="2.5rem"
      />{/if}
  </div>
  <div class="titles">
    {#if !player.online}
      <strong>{m.jukebox_page_player_asleep({ name: player.name })}</strong>
      <span>{m.jukebox_page_wake()}</span>
    {:else if hasCard}
      <strong>{player.card_title}</strong>
      {#if player.chapter_title}<span>{player.chapter_title}</span>{/if}
    {:else if other}
      <strong>{other}</strong>
      {#if canPlay}<span>{m.jukebox_page_pick()}</span>{/if}
    {:else}
      <strong>{m.jukebox_page_nothing()}</strong>
      {#if canPlay}<span>{m.jukebox_page_pick()}</span>{/if}
    {/if}
  </div>
</div>

<style>
  .now {
    grid-area: now;
    display: grid;
    grid-template-columns: auto 1fr;
    gap: 0.75rem;
    align-items: center;
    min-width: 0;
  }
  .cover {
    display: grid;
    place-items: center;
    width: 5rem;
    height: 5rem;
    border-radius: var(--radius-md);
    overflow: hidden;
    background: var(--bg-surface-raised);
    color: var(--text-secondary);
  }
  .cover img {
    width: 100%;
    height: 100%;
    object-fit: cover;
  }
  .titles {
    display: grid;
    gap: 0.3rem;
    min-width: 0;
  }
  .titles strong {
    font-family: var(--font-heading);
    font-size: 1.3rem;
    line-height: 1.2;
    overflow-wrap: break-word;
  }
  .titles span {
    color: var(--text-secondary);
    overflow-wrap: anywhere;
  }
  @media (max-width: 40rem) {
    .cover {
      width: 3.5rem;
      height: 3.5rem;
    }
    .titles strong {
      font-size: 1.05rem;
    }
    .now.chaptering .titles span {
      display: none;
    }
  }
  @media (min-width: 60rem) {
    .now.tall .cover {
      width: 7rem;
      height: 7rem;
    }
  }
  .now.stacked .cover {
    width: 6.5rem;
    height: 6.5rem;
  }
</style>
