<script lang="ts">
  // The Routines tab: each routine with its schedule, Run now and Edit, the editor, and
  // the run log. Routine events on the player stream refresh the log while the tab is open.
  import { onMount } from "svelte";
  import type { LibraryCard, RoutineList, RoutineView } from "../api/types.gen";
  import { emptyRoutine, getRoutines, routineInput, runRoutine } from "../routines";
  import { daysSummary, stepSummary, weekdayNames } from "../routine-labels";
  import { getPlayers } from "../players";
  import { getLibrary } from "../library";
  import { getAnnotations } from "../card-annotations";
  import { anyFavourite, getListeners } from "../listeners";
  import { watchPlayers } from "../player-stream";
  import { m } from "../paraglide/messages.js";
  import PageHeader from "./PageHeader.svelte";
  import Button from "./Button.svelte";
  import EmptyState from "./EmptyState.svelte";
  import Notice from "./Notice.svelte";
  import RoutineEditor from "./RoutineEditor.svelte";
  import RoutineRunLog from "./RoutineRunLog.svelte";
  import { clockTime } from "../time-format";

  let list = $state<RoutineList | null>(null);
  let players = $state<{ id: string; name: string }[]>([]);
  let cards = $state<LibraryCard[]>([]);
  let favourites = $state<ReadonlySet<string>>(new Set());
  let failed = $state(false);
  let editing = $state<RoutineView | "new" | null>(null);
  let refresh = $state(0);
  let started = $state(""),
    running = $state(0);
  const days = weekdayNames();
  const playerName = (id: string) => players.find((p) => p.id === id)?.name || m.player_unnamed();
  const cardTitle = (id: string) =>
    cards.find((c) => c.id === id)?.title || m.routine_card_unknown();
  const routineName = (id: number) =>
    list?.routines.find((r) => r.id === id)?.name || m.routine_unknown();

  async function load() {
    failed = false;
    try {
      const [routines, fleet, library] = await Promise.all([
        getRoutines(),
        getPlayers(),
        getLibrary().catch(() => null),
      ]);
      list = routines;
      players = fleet.players.map((p) => ({ id: p.id, name: p.name }));
      cards = library?.cards ?? [];
      void loadFavourites();
    } catch {
      failed = true;
    }
  }

  // Favourites only order the card picker; without them it lists every card.
  async function loadFavourites() {
    const [annotations, listeners] = await Promise.all([
      getAnnotations(AbortSignal.timeout(10000)).catch(() => null),
      getListeners().catch(() => null),
    ]);
    favourites = new Set([
      ...anyFavourite(listeners),
      ...(annotations?.cards.filter((card) => card.pinned).map((card) => card.card_id) ?? []),
    ]);
  }

  onMount(() => {
    void load();
    return watchPlayers(
      () => {},
      () => {},
      undefined,
      () => refresh++,
    );
  });

  function saved(routine: RoutineView) {
    if (!list) return;
    const known = list.routines.some((r) => r.id === routine.id);
    list.routines = known
      ? list.routines.map((r) => (r.id === routine.id ? routine : r))
      : [...list.routines, routine];
    editing = null;
  }

  async function run(routine: RoutineView, player: string) {
    running = routine.id;
    started = "";
    try {
      await runRoutine(routine.id, player);
      started = m.routine_started({ name: routine.name, player: playerName(player) });
      refresh++;
    } catch {
      started = m.routine_start_failed({ name: routine.name });
    } finally {
      running = 0;
    }
  }
</script>

<section aria-labelledby="routines-heading" class="grid gap-4">
  <PageHeader id="routines-heading" title={m.nav_routines()} intro={m.routines_intro()}>
    {#snippet actions()}
      {#if list && editing === null && list.routines.length < list.max_routines}
        <Button
          variant="primary"
          icon="plus"
          label={m.routine_new()}
          onclick={() => (editing = "new")}
        />
      {/if}
    {/snippet}
  </PageHeader>
  {#if failed}<Notice tone="error">{m.routines_failed()}</Notice><Button
      label={m.notify_reload()}
      onclick={() => void load()}
    />{/if}
  {#if !list && !failed}<p role="status" class="hint">{m.routines_loading()}</p>{/if}
  {#if started}<Notice>{started}</Notice>{/if}

  {#if list && editing !== null}
    <RoutineEditor
      routine={editing === "new" ? null : editing}
      start={editing === "new"
        ? emptyRoutine(players.length === 1 ? players.map((p) => p.id) : [])
        : routineInput(editing)}
      {cards}
      {favourites}
      routines={list.routines}
      {players}
      maxSteps={list.max_steps}
      maxTimes={list.max_times}
      onsaved={saved}
      ondeleted={(id) => {
        if (list) list.routines = list.routines.filter((r) => r.id !== id);
        editing = null;
      }}
      oncancel={() => (editing = null)}
    />
  {:else if list}
    {#if list.routines.length === 0}<EmptyState title={m.routines_empty_title()}>
        {m.routines_empty()}
      </EmptyState>{/if}
    <ul class="routines">
      {#each list.routines as routine (routine.id)}
        <li class:off={!routine.enabled}>
          <div class="summary">
            <strong>{routine.name}</strong>
            <span class="meta">
              {routine.enabled
                ? `${daysSummary(routine.days, days)} · ${routine.times.map((time) => clockTime(time)).join(", ") || m.routine_no_times()}`
                : m.routine_off()}
            </span>
            <span class="meta">
              {routine.players.map(playerName).join(", ") || m.routine_no_players_assigned()}
            </span>
            <span class="meta steps">
              {routine.steps.map((s) => stepSummary(s, cardTitle, routineName)).join(" → ")}
            </span>
          </div>
          <div class="actions">
            {#each routine.players as player (player)}
              <Button
                icon="play"
                label={routine.players.length === 1
                  ? m.routine_run_now()
                  : m.routine_run_on({ player: playerName(player) })}
                pending={running === routine.id}
                disabled={running !== 0}
                onclick={() => void run(routine, player)}
              />
            {/each}
            <Button variant="quiet" label={m.routine_edit()} onclick={() => (editing = routine)} />
          </div>
        </li>
      {/each}
    </ul>
  {/if}
  {#if list}<RoutineRunLog {players} {refresh} />{/if}
</section>

<style>
  .hint {
    color: var(--text-secondary);
  }
  .routines {
    display: grid;
    gap: 0.75rem;
    list-style: none;
    padding: 0;
    margin: 0;
  }
  .routines > li {
    display: flex;
    flex-wrap: wrap;
    align-items: flex-start;
    justify-content: space-between;
    gap: 0.75rem;
    padding: 0.9rem 1rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-lg);
    background: var(--bg-surface);
  }
  .routines > li.off {
    opacity: 0.7;
  }
  .summary {
    display: grid;
    gap: 0.2rem;
    min-width: 0;
    flex: 1 1 18rem;
  }
  strong {
    font-family: var(--font-heading);
    font-size: 1.05rem;
    overflow-wrap: anywhere;
  }
  .meta {
    color: var(--text-secondary);
    font-size: 0.85rem;
    overflow-wrap: anywhere;
  }
  .steps {
    font-size: 0.8rem;
  }
  .actions {
    display: flex;
    flex-wrap: wrap;
    gap: 0.5rem;
  }
</style>
