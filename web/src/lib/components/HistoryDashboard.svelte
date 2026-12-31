<script lang="ts">
  import { here } from "../navigation";
  import { onMount } from "svelte";
  import { m } from "../paraglide/messages.js";
  import {
    activityQuery,
    getHistory,
    historyPageQuery,
    inspectorCard,
    localDate,
    rangeDates,
    type HistoryRange,
  } from "../history";
  import { shellPaint } from "../player-colours";
  import type { ActivityDays, Entry, LibraryCard, PlayerView } from "../api/types.gen";
  import { getPlayers } from "../players";
  import { watchPlayers } from "../player-stream";
  import { ActivityNav } from "../activity-nav.svelte";
  import ActivityTabs from "./ActivityTabs.svelte";
  import CardInspector from "./CardInspector.svelte";
  import HistorySummary from "./HistorySummary.svelte";
  import BatteryDashboard from "./BatteryDashboard.svelte";
  import HeardDashboard from "./HeardDashboard.svelte";
  import StatsDashboard from "./StatsDashboard.svelte";
  import PageHeader from "./PageHeader.svelte";
  import Button from "./Button.svelte";
  import Notice from "./Notice.svelte";
  import EmptyState from "./EmptyState.svelte";
  import SimpleActivity from "./SimpleActivity.svelte";
  import { getActivityDays } from "../activity";
  import { weekDays } from "../activity-chart";
  import HistoryFilters from "./HistoryFilters.svelte";
  import HistoryEntryList from "./HistoryEntryList.svelte";

  // Each tab has its own address, with the player or child it shows; a player's page
  // links here with its player chosen.
  const nav = new ActivityNav();
  let tab = $derived(nav.view);
  function followLink() {
    nav.follow(here());
    const linked = nav.choices.listening.player;
    if (tab === "listening" && player !== linked) {
      player = linked;
      filtersOpen = linked !== "";
      void load();
    }
  }

  const today = new Date();
  // The 7-day range is today and the six days before it, as the "7 days" chip sets it.
  const week = rangeDates("week", today);
  const initialPlayer = nav.choices.listening.player;
  let from = $state(week.from);
  let to = $state(week.to);
  let player = $state(initialPlayer);
  let search = $state("");
  let simple = $state(true);
  let activity = $state<ActivityDays | null>(null);
  let players = $state<PlayerView[]>([]);
  let entries = $state<Entry[]>([]);
  let next = $state("");
  let loading = $state(false);
  let failed = $state(false);
  let oversized = $state(false);
  let selected = $state<LibraryCard | null>(null);
  let opener: HTMLElement | null = null;
  let controller: AbortController | null = null;
  let appliedQuery = $state("");
  let reportVersion = $state(0);
  let activityTimer: ReturnType<typeof setTimeout> | undefined;
  let liveKey = "";
  let range = $state<HistoryRange | "custom">("week");
  let filtersOpen = $state(initialPlayer !== "");
  let shells = $derived(new Map(players.map((p) => [p.id, shellPaint(p.shell_colour)])));

  function chooseRange(nextRange: HistoryRange | "custom") {
    range = nextRange;
    if (nextRange === "custom") {
      filtersOpen = true;
      return;
    }
    ({ from, to } = rangeDates(nextRange, new Date()));
    void load();
  }
  /** Stats opens one of its days in the list of what played. */
  function openDay(day: string) {
    range = "custom";
    from = day;
    to = day;
    filtersOpen = true;
    nav.open("listening");
    void load();
  }
  let invalid = $derived(!from || !to || from > to);
  let playerOptions = $derived([
    ...new Map<string, string>([
      ...entries.map((entry) => [entry.player_id, entry.player_name] as const),
      ...players.map((p) => [p.id, p.name] as const),
    ]),
  ]);

  async function load(
    more = false,
    query = more ? appliedQuery : activityQuery(from, to, player, search),
  ) {
    if (invalid && query !== appliedQuery) return;
    if (tab === "listening") nav.chosen("listening", player);
    if (query !== appliedQuery) more = false;
    appliedQuery = query;
    controller?.abort();
    const current = new AbortController();
    controller = current;
    const timeout = setTimeout(() => current.abort(), 10000);
    loading = true;
    failed = false;
    oversized = false;
    if (!more) {
      entries = [];
      activity = null;
      next = "";
      reportVersion++;
    }
    const mode = simple;
    try {
      await loadActivity(mode, query, more, current);
    } catch (error) {
      if (controller === current) loadFailed(error);
    } finally {
      clearTimeout(timeout);
      if (controller === current) loading = false;
    }
  }

  async function loadActivity(
    mode: boolean,
    query: string,
    more: boolean,
    current: AbortController,
  ) {
    if (mode) {
      const days = await getActivityDays(query, current.signal);
      if (controller === current) activity = days;
      return;
    }
    const page = await getHistory(historyPageQuery(query, more ? next : ""), current.signal);
    if (controller !== current) return;
    entries = more ? [...entries, ...page.entries] : page.entries;
    next = page.next;
  }

  function loadFailed(error: unknown) {
    failed = true;
    oversized = error instanceof Error && error.message === "history_report_too_large";
  }

  function refreshActiveSessions(visible: PlayerView[]) {
    const key = visible
      .map((p) => [p.id, p.display_card_id, p.playback].join(":"))
      .sort()
      .join(",");
    if (key === liveKey) return;
    liveKey = key;
    clearTimeout(activityTimer);
    activityTimer = setTimeout(updateActiveSessions, 2500);
  }

  function updateActiveSessions() {
    if (!simple || tab !== "listening" || !appliedQuery || loading || document.hidden) return;
    const query = appliedQuery;
    const key = liveKey;
    const current = AbortSignal.timeout(6000);
    void getActivityDays(query, current)
      .then((data) => {
        if (simple && !loading && query === appliedQuery && key === liveKey) activity = data;
      })
      .catch(() => {});
  }

  function fleetChanged(visible: PlayerView[]) {
    const before = players
      .map((p) => p.id)
      .sort()
      .join(",");
    players = visible;
    refreshActiveSessions(visible);
    const ids = new Set(visible.map((p) => p.id));
    entries = entries.filter((entry) => ids.has(entry.player_id));
    if (activity)
      activity = {
        ...activity,
        sessions: activity.sessions.filter((row) =>
          ids.has(row.session.entries[0]?.player_id ?? ""),
        ),
      };
    if (selected && !entries.some((entry) => entry.card_id === selected?.id)) selected = null;
    if (player && !ids.has(player)) player = "";
    if (
      before !==
      visible
        .map((p) => p.id)
        .sort()
        .join(",")
    )
      void load(false, appliedQuery || activityQuery(from, to, player, search));
  }

  function selectView(value: boolean) {
    if (value === simple) return;
    simple = value;
    void load(false, appliedQuery || activityQuery(from, to, player, search));
  }

  function inspect(entry: Entry, event: MouseEvent) {
    opener = event.currentTarget instanceof HTMLElement ? event.currentTarget : null;
    selected = inspectorCard(entry);
  }

  onMount(() => {
    void load();
    let revision = 0;
    let active = true;
    const stop = watchPlayers(
      (fleet) => {
        revision++;
        if (fleet.status === "ready") fleetChanged(fleet.players);
      },
      () => {},
    );
    void getPlayers()
      .then((fleet) => {
        if (active && revision === 0 && fleet.status === "ready") fleetChanged(fleet.players);
      })
      .catch(() => {});
    const poll = setInterval(() => {
      if (players.some((p) => p.connection === "online" && p.playback === "playing"))
        updateActiveSessions();
    }, 20000);
    window.addEventListener("popstate", followLink);
    return () => {
      active = false;
      window.removeEventListener("popstate", followLink);
      clearTimeout(activityTimer);
      clearInterval(poll);
      controller?.abort();
      stop();
    };
  });
</script>

<section aria-labelledby="history-title">
  <PageHeader id="history-title" title={m.nav_history()} intro={m.history_explanation()}>
    {#snippet actions()}<Button
        icon="refresh"
        iconOnly
        label={m.history_refresh()}
        pending={loading}
        disabled={invalid}
        onclick={() => void load()}
      />{/snippet}
  </PageHeader>
  <ActivityTabs view={tab} href={(view) => nav.href(view)} />
  {#key nav.visit}
    {#if tab === "battery"}<BatteryDashboard
        player={nav.choices.battery.player}
        onchoose={(id) => nav.chosen("battery", id)}
      />
    {:else if tab === "stats"}<StatsDashboard
        {players}
        player={nav.choices.stats.player}
        child={nav.choices.stats.child}
        onday={openDay}
        onscope={(id, child) => nav.chosen("stats", id, child)}
      />
    {:else if tab === "heard"}<HeardDashboard
        {shells}
        child={nav.choices.heard.child}
        onchoose={(child) => nav.chosen("heard", "", child)}
      />{/if}
  {/key}
  {#if tab === "listening"}
    <HistoryFilters
      {simple}
      {range}
      bind:from
      bind:to
      bind:player
      bind:search
      bind:filtersOpen
      {playerOptions}
      {invalid}
      {loading}
      onselectview={selectView}
      onchooserange={chooseRange}
      onsubmit={() => void load()}
    />
    {#if failed}<Notice tone="error">
        {oversized ? m.history_report_too_large() : m.history_failed()}
      </Notice>{/if}
    <div aria-busy={loading}>
      {#if loading && entries.length === 0}<p role="status" class="empty">
          {m.history_loading()}
        </p>{/if}
      {#if !loading && !failed && (simple ? !activity?.sessions.length : entries.length === 0)}<EmptyState
          title={m.history_empty_title()}
        >
          {m.history_empty()}
        </EmptyState>{/if}
      {#if simple}
        {#if activity}<SimpleActivity
            data={activity}
            {players}
            week={range === "week" && activity.sessions.length ? weekDays(to) : null}
            today={localDate(new Date())}
          />{/if}
      {:else}
        <HistoryEntryList
          {entries}
          {shells}
          {next}
          {loading}
          oninspect={inspect}
          onmore={() => void load(true)}
        />
      {/if}
    </div>
    {#if !simple && appliedQuery}{#key reportVersion}<HistorySummary
          query={appliedQuery}
          oninspect={(card, element) => {
            opener = element;
            selected = card;
          }}
        />{/key}{/if}
  {/if}
</section>
{#if selected}{#key selected.id}<CardInspector
      card={selected}
      onclose={() => {
        selected = null;
        opener?.focus();
      }}
    />{/key}{/if}

<style>
  .empty {
    color: var(--text-secondary);
    padding-block: 1rem;
  }
</style>
