<script lang="ts">
  // Activity's Stats tab: one period and one scope for every figure above the calendar.
  import { onMount } from "svelte";
  import { m } from "../paraglide/messages.js";
  import type { Listener, ListeningReport, PlayerView } from "../api/types.gen";
  import { getListeners } from "../listeners";
  import { getListeningReport, type ListeningKind } from "../listening";
  import {
    daysIn,
    periodOf,
    periodTitle,
    stepPeriod,
    type Period,
    type Span,
  } from "../listening-period";
  import { isListener, LONGEST_LISTENER_DAYS, scopeQuery } from "../listening-scope";
  import { childFromSlug, childSlug } from "../activity-route";
  import Button from "./Button.svelte";
  import EmptyState from "./EmptyState.svelte";
  import Icon from "./Icon.svelte";
  import Notice from "./Notice.svelte";
  import ListeningScopePicker from "./ListeningScopePicker.svelte";
  import ReviewPage from "./ReviewPage.svelte";
  import StatsCalendar from "./StatsCalendar.svelte";
  import StatsDays from "./StatsDays.svelte";
  import StatsFigures from "./StatsFigures.svelte";

  // player and child come from the address; onscope tells it what Stats now shows.
  let {
    players,
    player = "",
    child = "",
    onday,
    onscope,
  }: {
    players: PlayerView[];
    player?: string;
    child?: string;
    onday: (day: string) => void;
    onscope?: (player: string, child: string) => void;
  } = $props();
  const spans: [Span, () => string][] = [
    ["days7", m.history_week],
    ["days30", m.history_month],
    ["month", m.stats_month],
    ["year", m.stats_year],
    ["custom", m.history_custom],
  ];
  let span = $state<Span>("days7");
  let period = $state<Period | null>(null);
  // svelte-ignore state_referenced_locally (a player's page links here with its player chosen)
  let scope = $state(player ? `player:${player}` : "");
  let report = $state.raw<ListeningReport | null>(null);
  let listeners = $state.raw<Listener[]>([]);
  let loading = $state(false),
    failed = $state(false);
  let reviewing = $state(false);
  let from = $state(""),
    to = $state("");
  let controller: AbortController | null = null;

  let today = $state("");
  let oneChild = $derived(period === null || daysIn(period) <= LONGEST_LISTENER_DAYS);
  let next = $derived(period ? stepPeriod(span, period, 1) : null);
  let kind = $derived<ListeningKind>(span === "month" || span === "year" ? span : "week");
  // The 7 days to today are still filling, so a week in review opens on the last full ones;
  // an earlier week, a month or a year opens as Stats shows it.
  let reviewed = $derived(
    period && (kind !== "week" || (span === "days7" && period.last < today)) ? period : undefined,
  );
  const calls: Record<ListeningKind, () => string> = {
    week: m.stats_review_week,
    month: m.stats_review_month,
    year: m.stats_review_year,
  };

  async function load() {
    controller?.abort();
    const current = new AbortController();
    controller = current;
    loading = true;
    failed = false;
    try {
      report = null;
      if (isListener(scope) && !oneChild) return;
      const answer = await getListeningReport(
        { ...period, kind: span === "month" || span === "year" ? span : "", ...scopeQuery(scope) },
        AbortSignal.any([current.signal, AbortSignal.timeout(30000)]),
      );
      if (controller !== current) return;
      today = answer.today;
      report = answer;
      period ??= { first: answer.first, last: answer.last };
    } catch {
      if (controller === current) failed = true;
    } finally {
      if (controller === current) loading = false;
    }
  }

  function choose(value: Span) {
    span = value;
    if (value === "custom") {
      from = period?.first ?? today;
      to = period?.last ?? today;
      return;
    }
    if (today) period = periodOf(value, today);
    void load();
  }
  function step(move: -1 | 1) {
    if (!period) return;
    period = stepPeriod(span, period, move);
    from = period.first;
    to = period.last;
    void load();
  }
  function custom(event: SubmitEvent) {
    event.preventDefault();
    period = { first: from, last: to };
    void load();
  }

  /** The address names a player, or a child by name. */
  function tell() {
    const id = isListener(scope) ? scopeQuery(scope).listener : 0;
    const kid = listeners.find((item) => item.id === id);
    onscope?.(scopeQuery(scope).player, kid ? childSlug(kid.name) : "");
  }
  function scoped(value: string) {
    scope = value;
    tell();
    void load();
  }

  onMount(() => {
    // The children are an extra choice; Stats works without them.
    const people = getListeners()
      .then((view) => {
        listeners = view.listeners;
      })
      .catch(() => {});
    if (!child) void load();
    else
      void people.then(() => {
        const id = childFromSlug(child, listeners);
        if (id) scope = `listener:${id}`;
        tell();
        void load();
      });
    return () => controller?.abort();
  });
</script>

<div class="stats" aria-busy={loading}>
  <div class="spans" role="radiogroup" aria-label={m.history_range()}>
    {#each spans as [value, label] (value)}<button
        type="button"
        role="radio"
        aria-checked={span === value}
        class:chosen={span === value}
        onclick={() => choose(value)}
      >
        {label()}
      </button>{/each}
  </div>
  <ListeningScopePicker value={scope} {players} {listeners} onchange={scoped} />
  {#if isListener(scope) && !oneChild}<p class="note">{m.stats_listener_limit()}</p>{/if}
  {#if span === "custom"}
    <form onsubmit={custom}>
      <label>{m.history_from()}<input type="date" bind:value={from} max={today} required /></label>
      <label>{m.history_to()}<input type="date" bind:value={to} min={from} required /></label>
      <Button type="submit" label={m.history_apply()} disabled={!from || !to || from > to} />
    </form>
  {/if}
  <div class="stepper">
    <Button
      icon="earlier"
      iconOnly
      label={m.stats_earlier()}
      disabled={!period}
      onclick={() => step(-1)}
    />
    <strong aria-live="polite">{period ? periodTitle(span, period) : ""}</strong>
    <Button
      icon="later"
      iconOnly
      label={m.stats_later()}
      disabled={!next || next.first > today}
      onclick={() => step(1)}
    />
  </div>
  {#if failed}<Notice tone="error">{m.stats_failed()}</Notice>{/if}
  {#if !report && loading}<p role="status" class="note">{m.stats_loading()}</p>{/if}
  {#if report}
    {#if report.milliseconds === 0}<EmptyState title={m.stats_empty_title()}>
        {m.stats_empty()}
      </EmptyState>{:else}
      <StatsFigures {report} />
      <StatsDays {report} {onday} />
    {/if}
    {#if !isListener(scope)}<StatsCalendar {report} {onday} />{/if}
    {#if report.tracked_from || report.milliseconds}
      <button type="button" class="review" onclick={() => (reviewing = true)}>
        <span><b>{calls[kind]()}</b><span>{m.stats_review_help()}</span></span><Icon
          name="later"
          size="1.5rem"
        />
      </button>
    {/if}
    <p class="note">{m.stats_note()}</p>
  {/if}
</div>
{#if reviewing && report}<ReviewPage
    {today}
    {scope}
    {players}
    {listeners}
    {kind}
    period={reviewed}
    onclose={() => (reviewing = false)}
  />{/if}

<style>
  .stats {
    display: grid;
    gap: 0.75rem;
  }
  .spans {
    display: flex;
    flex-wrap: wrap;
    gap: 0.5rem;
  }
  .spans button {
    min-height: var(--hit-target);
    padding: 0.4rem 1rem;
    border: 1px solid var(--border-subtle);
    border-radius: 999px;
    background: var(--bg-surface);
    font-size: 0.9rem;
    font-weight: 550;
  }
  .spans .chosen {
    border-color: var(--accent-kit);
    background: color-mix(in srgb, var(--accent-kit) 12%, var(--bg-surface));
    box-shadow: inset 0 0 0 1px var(--accent-kit);
  }
  input {
    min-width: 0;
    max-width: 100%;
    min-height: var(--hit-target);
    padding: 0.5rem 0.7rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
    background: var(--bg-surface);
    color: var(--text-primary);
    font-weight: 400;
  }
  form {
    display: flex;
    flex-wrap: wrap;
    align-items: end;
    gap: 0.6rem;
  }
  form label {
    display: grid;
    gap: 0.3rem;
    font-size: 0.85rem;
  }
  .stepper {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 0.5rem;
  }
  .stepper strong {
    font-family: var(--font-heading);
    text-align: center;
  }
  .review {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 1rem;
    width: 100%;
    padding: 1rem;
    border-radius: var(--radius-md);
    background: var(--accent-kit);
    color: var(--text-on-accent);
    text-align: start;
  }
  .review b {
    display: block;
    font-family: var(--font-heading);
    font-size: 1.1rem;
  }
  .note {
    color: var(--text-secondary);
    font-size: 0.85rem;
    max-width: 75ch;
  }
</style>
