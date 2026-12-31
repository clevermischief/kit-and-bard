<script lang="ts">
  import { go } from "../navigation";
  import { onMount, tick, untrack } from "svelte";
  import type { PlayerList } from "../api/types.gen";
  import { getPlayers } from "../players";
  import { watchPlayers } from "../player-stream";
  import { samplePlayers } from "../player-fixtures";
  import { m } from "../paraglide/messages.js";
  import PlayerTile from "./PlayerTile.svelte";
  import PauseAllPlayers from "./PauseAllPlayers.svelte";
  import PageHeader from "./PageHeader.svelte";
  import ReconnectButton from "./ReconnectButton.svelte";
  import Button from "./Button.svelte";
  import Notice from "./Notice.svelte";
  import EmptyState from "./EmptyState.svelte";
  import { getConnection } from "../connection-text";

  // route is the player whose own page is open, or "" for every player. The page uses this
  // page's live data, and the tiles stay in place underneath so Back returns to the same spot.
  // active is whether the Players tab is on screen.
  let { player: route = "", active = true }: { player?: string; active?: boolean } = $props();
  // The connection banner listens to this page's stream and explains a lost one.
  const connection = getConnection();
  let report = $state<PlayerList | null>(null);
  let busy = $state(false);
  let failed = $state(false);
  let demo = $state(false);
  let reconnecting = $state(false);
  let revision = 0;
  let routineChanges = $state(0);
  let players = $derived(demo ? samplePlayers() : reconnecting ? [] : (report?.players ?? []));

  async function load() {
    if (busy) return;
    busy = true;
    failed = false;
    const started = revision;
    try {
      const result = await getPlayers();
      if (started === revision) report = result;
    } catch {
      if (started === revision) {
        report = null;
        failed = true;
      }
    } finally {
      busy = false;
    }
  }

  // What an empty page says: a title, one line of help, illustration, and whether signing in is next.
  let empty = $derived.by(
    (): { title: string; help: string; connect: boolean; art: "kit" | "hero" | "unavailable" } => {
      const status = report?.status;
      if (failed || reconnecting)
        return {
          title: m.players_unreachable_title(),
          help: "",
          connect: false,
          art: "unavailable",
        };
      if (status === "not_linked")
        return {
          title: m.players_connect_title(),
          help: m.players_not_linked(),
          connect: true,
          art: "hero",
        };
      if (status === "needs_sign_in")
        return {
          title: m.players_signin_title(),
          help: m.players_sign_in(),
          connect: true,
          art: "hero",
        };
      if (status === "unavailable")
        return {
          title: m.players_unreachable_title(),
          help: m.players_source_unavailable(),
          connect: false,
          art: "unavailable",
        };
      return { title: m.players_none_title(), help: m.players_empty(), connect: false, art: "kit" };
    },
  );

  onMount(() => {
    void load();
  });

  // Opening a player's page from the tiles remembers where the tiles were scrolled; Back goes
  // back through the browser's history then, and to the tiles directly after a shared link.
  let shownRoute = untrack(() => route),
    wasActive = untrack(() => active),
    returnTo = 0,
    fromTiles = false;
  $effect.pre(() => {
    const next = route,
      visible = active;
    if (next === shownRoute) {
      wasActive = visible;
      return;
    }
    if (next && !shownRoute) {
      returnTo = wasActive ? window.scrollY : 0;
      fromTiles = wasActive;
    }
    const target = next ? 0 : returnTo;
    shownRoute = next;
    wasActive = visible;
    void tick().then(() => window.scrollTo(0, target));
  });
  function back() {
    if (fromTiles) {
      fromTiles = false;
      history.back();
    } else go("/players");
  }
  let opened = $derived(route ? (players.find((p) => p.id === route) ?? null) : null);

  $effect(() => {
    if (demo) return;
    return watchPlayers(
      (fleet) => {
        revision++;
        report = fleet;
        failed = false;
        reconnecting = false;
      },
      () => {
        revision++;
        report = null;
        reconnecting = true;
      },
      connection ? () => connection.stream() : undefined,
      () => routineChanges++,
    );
  });
</script>

{#if route}
  {#await import("./PlayerPage.svelte") then { default: PlayerPage }}
    <PlayerPage
      id={route}
      player={opened}
      {players}
      ready={demo || (!reconnecting && report?.status === "ready")}
      loading={!demo && busy && !report}
      readOnly={demo}
      {routineChanges}
      onback={back}
    />
  {/await}
{/if}
<section aria-labelledby="players-heading" class="grid gap-4" hidden={route !== ""}>
  <PageHeader id="players-heading" title={m.nav_players()} intro={m.players_intro()}>
    {#snippet actions()}
      {#if !demo}<Button
          icon="refresh"
          iconOnly
          label={m.players_refresh()}
          pending={busy}
          onclick={() => void load()}
        />{/if}
      {#if demo}<Button
          label={m.players_close_sample()}
          pressed
          onclick={() => (demo = false)}
        />{/if}
    {/snippet}
  </PageHeader>
  {#if !demo && !reconnecting && report?.status === "ready" && players.length > 0}<PauseAllPlayers
      {players}
    />{/if}
  {#if demo}<Notice>{m.players_sample_notice()}</Notice>
  {:else if busy && players.length === 0}<p role="status" class="text-muted">
      {m.players_loading()}
    </p>
  {:else if failed}<Notice tone="error">{m.players_load_failed()}</Notice>
  {:else if reconnecting && !connection?.notice}<Notice tone="warn">
      {m.players_reconnecting()}
    </Notice>{/if}
  {#if !demo && players.length === 0 && !(busy && !report && !failed)}
    <EmptyState art={empty.art} title={empty.title}>
      {#if empty.help}{empty.help}{/if}
      {#snippet actions()}
        {#if empty.connect && report?.status === "needs_sign_in"}
          {#if connection?.banner?.kind !== "sign_in" || connection.banner.grant !== "players"}<ReconnectButton
              grant="players"
            />{/if}
        {:else if empty.connect}<Button
            variant="primary"
            icon="link"
            label={m.players_connect_action()}
            onclick={() => {
              go("/settings");
            }}
          />{/if}
        <Button label={m.players_show_sample()} onclick={() => (demo = true)} />
      {/snippet}
    </EmptyState>
  {/if}
  <div class="player-grid">
    {#each players as player (player.id)}<PlayerTile
        {player}
        readOnly={demo}
        visiblePlayers={players.map((p) => p.id)}
        {routineChanges}
      />{/each}
  </div>
</section>

<style>
  .player-grid {
    display: grid;
    gap: 1.1rem;
    align-items: start;
    grid-template-columns: repeat(auto-fit, minmax(min(100%, 285px), 1fr));
  }
  @media (max-width: 639px) {
    .player-grid {
      grid-template-columns: 1fr;
      gap: 0.75rem;
    }
  }
</style>
