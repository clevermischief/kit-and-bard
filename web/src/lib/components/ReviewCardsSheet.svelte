<script lang="ts">
  // Which pictures a kind of review shows, and their order. Kept on the server, so both
  // parents see the same set.
  import { m } from "../paraglide/messages.js";
  import { cardLabel } from "../review/labels";
  import { hasEnough, offeredCards, type ReviewCard } from "../review/scene";
  import type { ReviewSession } from "../review/session.svelte";
  import Button from "./Button.svelte";
  import Notice from "./Notice.svelte";
  import Sheet from "./Sheet.svelte";

  let { session, onclose }: { session: ReviewSession; onclose: () => void } = $props();
  // svelte-ignore state_referenced_locally (a draft of the set that was open)
  let chosen = $state<ReviewCard[]>([...session.cards]);
  let others = $derived(offeredCards(session.kind).filter((card) => !chosen.includes(card)));
  let busy = $state(false),
    failed = $state(false);
  let sheet: Sheet;
  const helps = {
    week: m.review_choose_help_week,
    month: m.review_choose_help_month,
    year: m.review_choose_help_year,
  };

  function toggle(card: ReviewCard) {
    chosen = chosen.includes(card) ? chosen.filter((other) => other !== card) : [...chosen, card];
  }
  function move(at: number, by: -1 | 1) {
    const next = [...chosen],
      [card] = next.splice(at, 1);
    if (card) next.splice(at + by, 0, card);
    chosen = next;
  }
  function usable(card: ReviewCard): boolean {
    return session.scene !== null && hasEnough(card, session.scene.report, session.choices);
  }
  async function save(cards: ReviewCard[]) {
    if (busy) return;
    busy = true;
    failed = false;
    try {
      await session.choose(cards);
      sheet.close();
    } catch {
      failed = true;
    } finally {
      busy = false;
    }
  }
</script>

{#snippet row(card: ReviewCard, at: number)}
  {@const label = cardLabel(card, session.kind)}
  <li>
    <label>
      <input
        type="checkbox"
        checked={at >= 0}
        disabled={busy || (at >= 0 && chosen.length === 1)}
        onchange={() => toggle(card)}
      />
      <span>
        <b>{label.name}</b><small>{usable(card) ? label.help : m.review_not_enough()}</small>
      </span>
    </label>
    {#if at >= 0}
      <Button
        icon="up"
        iconOnly
        variant="quiet"
        label={m.review_move_up({ name: label.name })}
        disabled={busy || at === 0}
        onclick={() => move(at, -1)}
      />
      <Button
        icon="chevron"
        iconOnly
        variant="quiet"
        label={m.review_move_down({ name: label.name })}
        disabled={busy || at === chosen.length - 1}
        onclick={() => move(at, 1)}
      />
    {/if}
  </li>
{/snippet}

<Sheet bind:this={sheet} title={m.review_choose()} {onclose}>
  <p class="help">{helps[session.kind]()}</p>
  <ul>
    {#each chosen as card, at (card)}{@render row(card, at)}{/each}
  </ul>
  {#if others.length}<h3>{m.review_more_cards()}</h3>
    <ul>
      {#each others as card (card)}{@render row(card, -1)}{/each}
    </ul>{/if}
  {#if failed}<Notice tone="error">{m.review_choose_failed()}</Notice>{/if}
  {#snippet footer()}
    <Button label={m.review_usual()} disabled={busy} onclick={() => void save([])} />
    <Button
      variant="primary"
      label={m.review_done()}
      pending={busy}
      onclick={() => void save(chosen)}
    />
  {/snippet}
</Sheet>

<style>
  .help {
    color: var(--text-secondary);
    font-size: 0.9rem;
  }
  h3 {
    margin-top: 1rem;
    font-family: var(--font-heading);
    font-weight: 700;
  }
  ul {
    list-style: none;
    padding: 0;
  }
  li {
    display: flex;
    align-items: center;
    border-bottom: 1px solid var(--border-subtle);
  }
  label {
    flex: 1;
    min-width: 0;
    display: flex;
    align-items: center;
    gap: 0.75rem;
    min-height: var(--hit-target);
    padding-block: 0.5rem;
  }
  input {
    flex: none;
    width: 1.25rem;
    height: 1.25rem;
    accent-color: var(--accent-kit);
  }
  b {
    display: block;
    font-weight: 600;
  }
  small {
    display: block;
    color: var(--text-secondary);
    font-size: 0.85rem;
  }
</style>
