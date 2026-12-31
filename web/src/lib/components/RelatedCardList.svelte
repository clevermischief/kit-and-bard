<script lang="ts">
  import type { RelatedCard } from "../api/types.gen";
  import { m } from "../paraglide/messages.js";
  const {
    cards,
    currentID,
    disabled = false,
    onopen,
  }: {
    cards: RelatedCard[];
    currentID: string;
    disabled?: boolean;
    onopen: (card: RelatedCard) => void;
  } = $props();
</script>

<ul>
  {#each cards as card (card.id)}
    <li>
      {#if card.position !== null}<span class="position">
          {m.series_position_value({ position: String(card.position) })}
        </span>{/if}
      {#if card.id === currentID}<strong aria-current="true">{card.title}</strong>{:else}<button
          type="button"
          {disabled}
          onclick={() => onopen(card)}
        >
          {card.title}
        </button>{/if}
      <small>
        {card.kind === "official"
          ? m.card_yoto()
          : card.kind === "myo"
            ? m.library_myo()
            : m.library_other()}{#if card.archived}
          · {m.library_archived()}{/if}
      </small>
    </li>
  {/each}
</ul>

<style>
  ul {
    list-style: none;
    padding: 0;
    display: grid;
    gap: 0.4rem;
  }
  li {
    display: flex;
    flex-wrap: wrap;
    gap: 0.4rem;
    align-items: center;
    overflow-wrap: anywhere;
  }
  button {
    min-height: var(--hit-target);
    text-align: start;
    color: var(--accent-kit);
    text-decoration: underline;
  }
  small,
  .position {
    color: var(--text-secondary);
    font-size: 0.8rem;
  }
</style>
