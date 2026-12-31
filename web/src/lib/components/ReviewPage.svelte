<script lang="ts">
  // In review: a week, month or year as pictures to look through, adjust and share.
  import { onMount, tick } from "svelte";
  import type { Listener, PlayerView } from "../api/types.gen";
  import ListeningScopePicker from "./ListeningScopePicker.svelte";
  import { m } from "../paraglide/messages.js";
  import type { ListeningKind } from "../listening";
  import type { Period } from "../listening-period";
  import { isListener } from "../listening-scope";
  import { cardLabel } from "../review/labels";
  import { ReviewSession } from "../review/session.svelte";
  import Button from "./Button.svelte";
  import EmptyState from "./EmptyState.svelte";
  import Icon from "./Icon.svelte";
  import Notice from "./Notice.svelte";
  import ReviewCardsSheet from "./ReviewCardsSheet.svelte";
  import ReviewCoversSheet from "./ReviewCoversSheet.svelte";
  import ReviewEditSheet from "./ReviewEditSheet.svelte";
  import ReviewPicture from "./ReviewPicture.svelte";
  import ReviewShareSheet from "./ReviewShareSheet.svelte";
  import Sheet from "./Sheet.svelte";

  let {
    today,
    scope,
    players,
    listeners,
    kind,
    period,
    onclose,
  }: {
    today: string;
    scope: string;
    players: PlayerView[];
    listeners: Listener[];
    kind: ListeningKind;
    period?: Period | undefined;
    onclose: () => void;
  } = $props();
  // svelte-ignore state_referenced_locally (initial selection comes from Stats)
  const session = new ReviewSession(today, scope);
  const kinds: [ListeningKind, () => string][] = [
    ["week", m.review_week],
    ["month", m.review_month],
    ["year", m.review_year],
  ];
  let sheet = $state<"cards" | "covers" | "edit" | "share" | null>(null);
  let index = $state(0);
  let stage = $state<HTMLElement>();
  let pictures = $derived(session.pictures);
  let place = $derived(Math.max(0, Math.min(index, pictures.length - 1)));
  let current = $derived(pictures[place]);

  function scrolled() {
    if (!stage) return;
    const box = stage.getBoundingClientRect(),
      middle = box.left + box.width / 2;
    const at = [...stage.children].findIndex(
      (child) => child.getBoundingClientRect().right >= middle,
    );
    if (at >= 0) index = at;
  }
  function go(to: number) {
    const calm = matchMedia("(prefers-reduced-motion: reduce)").matches;
    stage?.children[to]?.scrollIntoView({
      behavior: calm ? "auto" : "smooth",
      inline: "center",
      block: "nearest",
    });
  }
  async function restart(load: Promise<void>) {
    await load;
    await tick();
    index = 0;
    stage?.scrollTo({ left: 0 });
  }

  onMount(() => {
    void session.open(kind, period);
    return () => session.close();
  });
</script>

<Sheet title={m.review_title()} size="page" {onclose}>
  <ListeningScopePicker
    value={session.scope}
    {players}
    {listeners}
    onchange={(value) => {
      sheet = null;
      void restart(session.setScope(value));
    }}
  />
  {#if isListener(session.scope)}<p class="quiet">{m.stats_listener_limit()}</p>{/if}
  <div class="kinds" role="radiogroup" aria-label={m.review_kind()}>
    {#each kinds as [value, name] (value)}
      <button
        type="button"
        role="radio"
        aria-checked={session.kind === value}
        class:chosen={session.kind === value}
        disabled={value === "year" && isListener(session.scope)}
        onclick={() => void restart(session.open(value))}
      >
        {name()}
      </button>
    {/each}
  </div>
  <div class="stepper">
    <Button
      icon="earlier"
      iconOnly
      label={m.stats_earlier()}
      onclick={() => void restart(session.step(-1))}
    />
    {#if session.kind === "week"}
      <label class="dates">
        <span>{session.title}</span><input
          type="date"
          aria-label={m.review_week_starts()}
          value={session.period.first}
          max={today}
          onchange={(event) => {
            if (event.currentTarget.value) void restart(session.startOn(event.currentTarget.value));
          }}
        />
      </label>
    {:else}<strong class="dates">{session.title}</strong>{/if}
    <Button
      icon="later"
      iconOnly
      label={m.stats_later()}
      disabled={!session.hasNext}
      onclick={() => void restart(session.step(1))}
    />
  </div>
  {#if session.status === "failed"}<Notice tone="error">{m.review_failed()}</Notice>{/if}
  {#if session.status === "loading"}<p role="status" class="quiet">{m.review_loading()}</p>{/if}
  {#if session.status === "ready" && session.scene}
    {@const scene = session.scene}
    {#if current}
      <div
        class="stage"
        bind:this={stage}
        onscroll={scrolled}
        role="group"
        aria-label={m.review_pictures()}
      >
        {#each pictures as card, i (card)}<div class="shot">
            <ReviewPicture {card} {scene} active={i === place && sheet === null} />
          </div>{/each}
      </div>
      <p class="quiet" aria-live="polite">
        {m.review_picture_of({
          name: cardLabel(current, session.kind).name,
          number: place + 1,
          total: pictures.length,
        })}
      </p>
      <div class="actions">
        <Button label={m.review_covers()} onclick={() => (sheet = "covers")} />
        <Button label={m.review_edit()} onclick={() => (sheet = "edit")} />
        <Button variant="primary" label={m.review_share()} onclick={() => (sheet = "share")} />
      </div>
    {:else}<EmptyState title={m.stats_empty_title()}>{m.review_empty()}</EmptyState>{/if}
    <div class="strip">
      {#each pictures as card, i (card)}
        <button
          type="button"
          class="thumb"
          class:chosen={i === place}
          aria-label={cardLabel(card, session.kind).name}
          aria-current={i === place}
          onclick={() => go(i)}
        >
          <ReviewPicture {card} {scene} small />
        </button>
      {/each}
      <button type="button" class="thumb more" onclick={() => (sheet = "cards")}>
        <Icon name="plus" /><span>{m.review_choose_short()}</span>
      </button>
    </div>
    <p class="quiet"><a href="/settings/alerts" onclick={onclose}>{m.review_notice_link()}</a></p>
  {/if}
</Sheet>
{#if session.scene}
  {#if sheet === "cards"}<ReviewCardsSheet {session} onclose={() => (sheet = null)} />
  {:else if sheet === "covers"}<ReviewCoversSheet {session} onclose={() => (sheet = null)} />
  {:else if sheet === "edit"}<ReviewEditSheet {session} onclose={() => (sheet = null)} />
  {:else if sheet === "share" && current}<ReviewShareSheet
      scopeName={players.find((p) => session.scope === `player:${p.id}`)?.name ??
        listeners.find((l) => session.scope === `listener:${l.id}`)?.name ??
        m.stats_everyone()}
      scene={session.scene}
      card={current}
      {pictures}
      onclose={() => (sheet = null)}
    />{/if}
{/if}

<style>
  .kinds {
    margin-top: 0.6rem;
    display: flex;
    gap: 0.5rem;
  }
  .kinds button {
    flex: 1;
    min-height: var(--hit-target);
    border: 1px solid var(--border-subtle);
    border-radius: 999px;
    background: var(--bg-surface);
    font-size: 0.9rem;
    font-weight: 600;
  }
  .kinds .chosen {
    border-color: var(--accent-kit);
    background: color-mix(in srgb, var(--accent-kit) 12%, var(--bg-surface));
    box-shadow: inset 0 0 0 1px var(--accent-kit);
  }
  .kinds button:disabled {
    opacity: 0.5;
  }
  .stepper {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 0.5rem;
    margin-block: 0.75rem;
  }
  .dates {
    position: relative;
    display: grid;
    place-items: center;
    min-height: var(--hit-target);
    padding-inline: 0.5rem;
    font-family: var(--font-heading);
    font-weight: 700;
    text-align: center;
  }
  label.dates span {
    text-decoration: underline dotted;
    text-underline-offset: 0.3em;
  }
  .dates input {
    position: absolute;
    inset: 0;
    width: 100%;
    opacity: 0;
    cursor: pointer;
  }
  .dates input::-webkit-calendar-picker-indicator {
    position: absolute;
    inset: 0;
    width: 100%;
    height: 100%;
  }
  .dates:focus-within {
    outline: 2px solid var(--focus-ring);
    border-radius: var(--radius-sm);
  }
  .stage {
    display: flex;
    gap: 0.75rem;
    overflow-x: auto;
    scroll-snap-type: x mandatory;
    padding: 0.25rem max(8%, calc(50% - 11rem));
    scrollbar-width: none;
  }
  .shot {
    flex: 0 0 min(22rem, 100%);
    scroll-snap-align: center;
    box-shadow: var(--shadow-raised);
    border-radius: var(--radius-md);
  }
  .actions {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(6rem, 1fr));
    gap: 0.5rem;
    max-width: 26rem;
    margin: 0.75rem auto;
  }
  .strip {
    display: flex;
    gap: 0.5rem;
    overflow-x: auto;
    padding: 0.25rem;
    justify-content: safe center;
  }
  .thumb {
    flex: 0 0 3.25rem;
    padding: 2px;
    border: 2px solid transparent;
    border-radius: var(--radius-sm);
  }
  .thumb.chosen {
    border-color: var(--accent-bard);
  }
  .more {
    display: grid;
    place-items: center;
    align-content: center;
    gap: 0.2rem;
    flex-basis: auto;
    min-height: 4rem;
    padding-inline: 0.5rem;
    border: 2px dashed var(--border-subtle);
    color: var(--text-secondary);
    font-size: var(--font-size-min);
    font-weight: 600;
  }
  .quiet {
    margin-block: 0.5rem;
    text-align: center;
    color: var(--text-secondary);
    font-size: 0.9rem;
  }
  .quiet a {
    display: inline-block;
    padding-block: 0.6rem;
    color: var(--accent-kit);
    text-decoration: underline;
  }
</style>
