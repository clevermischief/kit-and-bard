<script lang="ts">
  // The drop-in jukebox page: picture-first, for children who may not
  // read yet. Every visit starts blank: a child picks a player, then a card, which plays at
  // once; its chapters show in the remote. Only the cards and the chapter list scroll. It uses
  // only the jukebox API with the key from its own address, like any dashboard would. The
  // address can add big arrows beside the cards and lay the page out in columns.
  import { MediaQuery } from "svelte/reactivity";
  import { onMount, untrack } from "svelte";
  import type { HeraldCard, HeraldCommand, JukeboxState } from "../api/types.gen";
  import type { PageLayout } from "../jukebox-address";
  import { JukeboxClient, JukeboxRefusal, playerFacts, withListener } from "../jukebox-client";
  import {
    DEFAULT_SORT,
    jukeboxOrder,
    loadScreenTheme,
    NOT_RANKED,
    pageLook,
    picksFor,
    popularQuery,
    saveScreenTheme,
    showTheme,
    type JukeboxSort,
    type Listening,
    type Ranked,
  } from "../jukebox-browse";
  import { cardStartEnabled } from "../player-controls";
  import { newSeed } from "../shuffle";
  import { parseTheme, type Theme } from "../theme";
  import { m } from "../paraglide/messages.js";
  import JukeboxHeader from "./JukeboxHeader.svelte";
  import JukeboxLook from "./JukeboxLook.svelte";
  import JukeboxMessage from "./JukeboxMessage.svelte";
  import JukeboxMiddle from "./JukeboxMiddle.svelte";
  import JukeboxPicks from "./JukeboxPicks.svelte";
  import JukeboxShelf from "./JukeboxShelf.svelte";
  import { runJukeboxStream } from "./jukebox-page-helpers";

  // address is the ?theme= the dashboard asked for, which wins over everything else.
  let {
    secret,
    address = "",
    arrows = false,
    layout = "",
  }: { secret: string; address?: Theme | ""; arrows?: boolean; layout?: PageLayout } = $props();
  // The key is fixed for the page's life: it is its address.
  const client = untrack(() => new JukeboxClient(secret));
  let phase = $state<"loading" | "ready" | "revoked" | "unreachable">("loading");
  // Raw state: a slow kiosk should not wrap hundreds of cards in proxies. The cards are
  // kept apart from the players, so a player report does not sort them again.
  let jukebox = $state.raw<JukeboxState | null>(null);
  let library = $state.raw<HeraldCard[]>([]);
  let viewers = $state(0);
  let busy = $state("");
  let notice = $state<{ code: string; at: number } | null>(null);
  let now = $state(Date.now());
  let noticeTimer: ReturnType<typeof setTimeout> | undefined;
  // What this visit chose. Nothing is chosen when the page opens, and Clear all goes back to that.
  let listening = $state<Listening>({ person: null, player: "" });
  let sort = $state<JukeboxSort>(DEFAULT_SORT);
  let seed = $state(newSeed());
  let ranked = $state.raw<Ranked>(NOT_RANKED);
  // While a card plays the cards are put away, until a child asks for another.
  let browsing = $state(false);
  // Columns need a screen wider than tall with room for three; otherwise the usual layout.
  const wide = new MediaQuery("(min-width: 56rem) and (orientation: landscape)");
  const short = new MediaQuery("(max-height: 36rem)");
  let columns = $derived(layout === "columns" && wide.current);
  let compact = $derived(layout === "compact" || (short.current && !columns));
  let picking = $state(false);
  let looking = $state(false);
  let screenTheme = $state<Theme | "">(loadScreenTheme());
  // A look picked on this visit wins even over the address's, until the page is opened again.
  let picked = $state<Theme | "">("");

  let player = $derived(jukebox?.players.find((p) => p.id === listening.player) ?? null);
  let controls = $derived(new Set(jukebox?.controls ?? []));
  // A card can start on an awake player with nothing in it, as on the player page.
  let canPlay = $derived(
    Boolean(
      jukebox?.open && controls.has("play") && player && cardStartEnabled(playerFacts(player)),
    ),
  );
  let cards = $derived(jukeboxOrder(library, sort, seed, ranked));
  let cardIn = $derived(
    Boolean(player && player.online && player.card_id && player.playback !== "stopped"),
  );
  let showCards = $derived(!compact && (columns || !cardIn || browsing));
  let look = $derived(pageLook(picked || address, screenTheme, parseTheme(jukebox?.theme)));
  $effect(() => {
    showTheme(look);
  });
  // Most popular and Last played follow the chosen child, else the chosen player, else the
  // household. They are read again when the chosen player starts another card,
  // which reorders the cards in place; only a new child or player starts them from the top.
  let rankedFor = $state("");
  let playingCard = $derived(player?.card_id ?? "");
  $effect(() => {
    const query = popularQuery(listening);
    void playingCard;
    if (phase !== "ready") return;
    client.popular(query).then(
      (order) => {
        if (popularQuery(listening) === query) {
          ranked = order;
          rankedFor = query;
        }
      },
      () => {
        ranked = NOT_RANKED;
      },
    );
  });

  /** Back to how the page opened: no player, no child, Last played, nothing open. */
  function clearAll() {
    listening = { person: null, player: "" };
    sort = DEFAULT_SORT;
    seed = newSeed();
    picking = false;
    notice = null;
    browsing = false;
  }

  // Tapping the chosen player again lets it go; another player starts from blank again.
  function choosePlayer(id: string) {
    const again = listening.player === id;
    clearAll();
    if (!again) listening = { person: null, player: id };
  }

  function choosePerson(id: number) {
    listening = { ...listening, person: listening.person === id ? null : id };
  }

  async function load(): Promise<boolean> {
    try {
      const state = await client.state();
      jukebox = state;
      if (state.cards !== library) library = state.cards;
      phase = "ready";
      document.title = jukebox.name;
      return true;
    } catch (error) {
      if (error instanceof JukeboxRefusal && error.status === 401) phase = "revoked";
      else if (!jukebox) phase = "unreachable";
      return false;
    }
  }

  onMount(() => {
    if (!client.hasSecret) {
      phase = "revoked";
      return;
    }
    const stop = new AbortController();
    void load().then((ok) => {
      if (ok || phase === "unreachable") {
        void runJukeboxStream(client, stop.signal, {
          onPlayers: ({ viewers: open, ...event }) => {
            viewers = open;
            if (jukebox) jukebox = { ...jukebox, ...event };
          },
          onChanged: () => void load(),
          onRevoked: () => {
            phase = "revoked";
          },
          reload: load,
          isRevoked: () => phase === "revoked",
        });
      }
    });
    const tick = setInterval(() => {
      now = Date.now();
    }, 1000);
    return () => {
      stop.abort();
      clearInterval(tick);
      clearTimeout(noticeTimer);
    };
  });

  function tell(code: string) {
    notice = { code, at: Date.now() };
    clearTimeout(noticeTimer);
    noticeTimer = setTimeout(() => {
      notice = null;
    }, 4000);
  }

  async function press(key: string, request: HeraldCommand): Promise<boolean> {
    if (!player || busy) return false;
    busy = key;
    try {
      await client.command(player.id, withListener(request, listening.person));
      notice = null;
      return true;
    } catch (error) {
      tell(error instanceof JukeboxRefusal ? error.code : "request_failed");
      if (error instanceof JukeboxRefusal && error.status === 401) phase = "revoked";
      return false;
    } finally {
      busy = "";
    }
  }

  // A card plays at once on the chosen player; its chapters then show in the remote.
  async function playCard(card: HeraldCard) {
    if (!player) {
      tell("choose_player");
      return;
    }
    picking = false;
    if (await press(`card-${card.id}`, { action: "play", card_id: card.id })) browsing = false;
  }
</script>

<main class="jukebox" class:columns class:compact aria-busy={phase === "loading"}>
  {#if phase === "revoked"}
    <JukeboxMessage icon="key" text={m.jukebox_page_revoked()} />
  {:else if phase === "unreachable"}
    <JukeboxMessage icon="offline" text={m.jukebox_page_unreachable()} />
  {:else if phase === "loading" || !jukebox}
    <JukeboxMessage icon="music" text={m.jukebox_page_loading()} quiet />
  {:else}
    <JukeboxHeader
      {columns}
      players={jukebox.players}
      chosen={listening.player}
      people={jukebox.people}
      person={listening.person}
      {viewers}
      onchoose={choosePlayer}
      onperson={choosePerson}
      onclear={clearAll}
      onlook={() => (looking = true)}
    />
    <JukeboxMiddle
      {jukebox}
      {player}
      {controls}
      {now}
      {busy}
      {client}
      {compact}
      {columns}
      {showCards}
      onbrowse={() => (browsing = true)}
      onpress={(key, request) => void press(key, request)}
    />
    <JukeboxShelf
      {cards}
      libraryCount={library.length}
      {sort}
      canPlayControl={controls.has("play")}
      enabled={canPlay || !player}
      playingId={player?.card_id ?? ""}
      hasPlayer={Boolean(player)}
      {cardIn}
      {showCards}
      {browsing}
      {compact}
      {columns}
      {arrows}
      {busy}
      resetKey={`${sort}:${seed}:${rankedFor}`}
      {notice}
      onsort={(next) => {
        if (next === "shuffle") seed = newSeed();
        sort = next;
      }}
      onpicks={() => (picking = true)}
      onbrowse={(open) => (browsing = open)}
      onplay={(card) => void playCard(card)}
    />
  {/if}
</main>

{#if picking && jukebox && phase === "ready"}
  <JukeboxPicks
    cards={library}
    who={picksFor(listening, jukebox.people)}
    enabled={canPlay || !player}
    {busy}
    onplay={(card) => void playCard(card)}
    onclose={() => (picking = false)}
  />
{/if}
{#if looking && phase === "ready"}
  <JukeboxLook
    theme={look}
    onchange={(theme) => {
      picked = theme;
      screenTheme = theme;
      saveScreenTheme(theme);
    }}
    onclose={() => (looking = false)}
  />
{/if}

<style>
  /* The page is exactly the screen: only the cards scroll. Pinned to the window rather
     than sized in dvh, which older tablets and wall-panel web views lack (the cards then
     shrank to nothing), and which the CSS minifier will not keep a fallback for. */
  .jukebox {
    position: fixed;
    inset: 0;
    display: flex;
    flex-direction: column;
    gap: 0.75rem;
    overflow: hidden;
    max-width: 90rem;
    margin: 0 auto;
    padding: max(0.75rem, env(safe-area-inset-top)) max(1rem, env(safe-area-inset-right))
      max(0.75rem, env(safe-area-inset-bottom)) max(1rem, env(safe-area-inset-left));
  }
  .jukebox > :global(*) {
    flex: none;
  }
  .jukebox > :global(.cards) {
    flex: 1 1 0;
    min-height: 0;
  }
  .jukebox.compact {
    overflow-y: auto;
  }
  .compact :global(.who) {
    flex-wrap: wrap;
  }
  .compact :global(.who button) {
    flex: 0 1 auto;
  }
  /* Columns: the players down the left, the playing card and its chapters in the
     middle, and a tall strip of cards four across on the right. */
  .jukebox.columns {
    display: grid;
    grid-template-columns: 9rem minmax(18rem, 0.85fr) minmax(0, 1.35fr);
    grid-template-rows: auto minmax(0, 1fr) auto;
    grid-template-areas: "players who browse" "players middle cards" "side middle cards";
    gap: 0.75rem;
  }
  .columns > :global(.browse) {
    grid-area: browse;
  }
  .columns > :global(.cards) {
    grid-area: cards;
  }
</style>
