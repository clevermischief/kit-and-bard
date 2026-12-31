<script lang="ts">
  import type { Card as ShortcutCard } from "../api/types.gen";
  import { bookmarkLabel } from "../bookmarks";
  import { m } from "../paraglide/messages.js";
  import ControlButton from "./ControlButton.svelte";
  import Icon from "./Icon.svelte";

  let {
    cards,
    showSeen,
    visiblePlayers,
    disabled,
    pendingCard,
    dates,
    onplay,
  }: {
    cards: ShortcutCard[];
    showSeen: boolean;
    visiblePlayers: string[];
    disabled: boolean;
    pendingCard: string;
    dates: Intl.DateTimeFormat;
    onplay: (card: ShortcutCard, mode?: "continue" | "start_over") => void;
  } = $props();
</script>

<ul>
  {#each cards as card (card.id)}
    <li>
      <ControlButton
        tile
        label={m.shortcut_play({ title: card.title })}
        {disabled}
        pending={pendingCard === card.id}
        onactivate={() => onplay(card)}
      >
        {#if card.cover_url}<img
            src={card.cover_url}
            alt=""
            referrerpolicy="no-referrer"
          />{:else}<span class="no-cover" aria-hidden="true">
            <Icon name="music" size="2rem" />
          </span>{/if}
        <span class="title">{card.title}</span>
        {#if showSeen && card.observed_at > 0}<small class="seen">
            {dates.format(card.observed_at)}
          </small>{/if}
      </ControlButton>
      {#if card.bookmark && visiblePlayers.includes(card.bookmark.player_id)}
        <div class="resume">
          <small
            title={m.bookmark_source({
              name: card.bookmark.player_name,
              date: dates.format(card.bookmark.observed_at),
            })}
          >
            {bookmarkLabel(card.bookmark)}
          </small>
          <ControlButton
            label={m.bookmark_continue_card({ title: card.title })}
            text={m.bookmark_continue()}
            {disabled}
            onactivate={() => onplay(card, "continue")}
          />
          <ControlButton
            label={m.bookmark_start_over_card({ title: card.title })}
            text={m.bookmark_start_over()}
            {disabled}
            onactivate={() => onplay(card, "start_over")}
          />
        </div>
      {/if}
    </li>
  {/each}
</ul>

<style>
  small {
    color: var(--text-secondary);
    font-size: 0.85rem;
  }
  ul {
    list-style: none;
    padding: 0;
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(min(100%, 9rem), 1fr));
    gap: 0.75rem;
  }
  li {
    display: grid;
    gap: 0.4rem;
    align-content: start;
    min-width: 0;
  }
  li :global(.tile) {
    height: 100%;
  }
  img,
  .no-cover {
    display: block;
    width: 100%;
    aspect-ratio: 250 / 396;
    object-fit: cover;
    background: var(--bg-surface-raised);
    filter: brightness(var(--art-brightness, 1));
  }
  .no-cover {
    display: grid;
    place-items: center;
    color: var(--text-secondary);
  }
  .title {
    display: block;
    padding: 0.45rem 0.55rem 0.1rem;
    font-size: 0.85rem;
    font-weight: 600;
    line-height: 1.3;
    overflow-wrap: anywhere;
  }
  .seen {
    display: block;
    padding: 0 0.55rem 0.45rem;
    font-size: var(--font-size-min);
  }
  .resume {
    display: grid;
    gap: 0.3rem;
  }
  .resume small {
    font-size: var(--font-size-min);
    overflow-wrap: anywhere;
  }
  @media (max-width: 639px) {
    ul {
      grid-template-columns: repeat(3, minmax(0, 1fr));
      gap: 0.6rem;
    }
    .title {
      font-size: 0.8rem;
    }
  }
  @media (max-width: 359px) {
    ul {
      grid-template-columns: repeat(2, minmax(0, 1fr));
    }
  }
</style>
