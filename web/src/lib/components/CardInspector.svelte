<script lang="ts">
  import { onMount, untrack, type Snippet } from "svelte";
  import type {
    Annotation,
    CardDetail,
    LibraryCard,
    ListenerCard,
    PlayerView,
    RelatedCard,
  } from "../api/types.gen";
  import { relatedInspectorCard } from "../card-relationships";
  import { getCardDetail, cardRuntime } from "../card-detail";
  import { metadataRows } from "../card-metadata";
  import { getPlayers } from "../players";
  import { watchPlayers } from "../player-stream";
  import { m } from "../paraglide/messages.js";
  import CardPhotoEditor from "./CardPhotoEditor.svelte";
  import CardPlayback from "./CardPlayback.svelte";
  import CardOrganization from "./CardOrganization.svelte";
  import CardFavourites from "./CardFavourites.svelte";
  import CardChapters from "./CardChapters.svelte";
  import CardBookmark from "./CardBookmark.svelte";
  import CardRelationships from "./CardRelationships.svelte";
  import StreamLimitEditor from "./StreamLimitEditor.svelte";
  import Sheet from "./Sheet.svelte";
  import Notice from "./Notice.svelte";
  import Button from "./Button.svelte";

  let {
    card,
    onclose,
    embargo,
    initialCrop = "",
    onphoto = () => {},
    fromPlayer = false,
    preferredPlayer = "",
    onorganized = () => {},
    onfavourites = () => {},
  }: {
    card: LibraryCard;
    initialCrop?: string;
    onphoto?: (card: LibraryCard) => void;
    embargo?: Snippet<[string]>;
    onclose: () => void;
    fromPlayer?: boolean;
    preferredPlayer?: string;
    onorganized?: (value: Annotation) => void;
    onfavourites?: (value: ListenerCard) => void;
  } = $props();
  let sheet: Sheet;
  let activeCard = $state(untrack(() => card));
  let detail = $state<CardDetail | null>(null);
  let failed = $state(false);
  let outsideLibrary = $state(false);
  let loading = $state(true);
  let players = $state<PlayerView[]>([]);
  let bookmarkBusy = $state(false),
    playbackBusy = $state(false);
  let organizationPending = $state(false),
    relationshipPending = $state(false),
    favouritesPending = $state(false);
  let bookmarkDraft = $state(false);
  let playerRevision = 0;
  let controller: AbortController;
  let deadline: ReturnType<typeof setTimeout> | undefined;
  let shown = $derived(detail?.card ?? activeCard);
  let tracks = $derived(
    detail?.chapters.reduce((sum, chapter) => sum + chapter.tracks.length, 0) ?? 0,
  );
  let rows = $derived(detail ? metadataRows(detail) : []);
  let hasStreams = $derived(
    detail?.chapters.some((chapter) => chapter.tracks.some((track) => track.type === "stream")) ??
      false,
  );
  let runtime = $derived(shown.duration ?? totalDuration(detail));

  function photoChanged(next: LibraryCard) {
    if (detail) detail = { ...detail, card: next };
    activeCard = next;
    onphoto(next);
  }
  function totalDuration(value: CardDetail | null): number | null {
    if (!value?.contents_available || value.chapters.some((ch) => ch.duration === null))
      return null;
    return value.chapters.reduce((sum, ch) => sum + (ch.duration ?? 0), 0);
  }
  async function load() {
    controller?.abort();
    clearTimeout(deadline);
    controller = new AbortController();
    const current = controller;
    deadline = setTimeout(() => current.abort(), 55000);
    failed = false;
    outsideLibrary = false;
    loading = true;
    try {
      const next = await getCardDetail(activeCard.id, current.signal);
      if (controller === current) detail = next;
    } catch (error) {
      if (current === controller) {
        outsideLibrary =
          fromPlayer && error instanceof Error && error.message === "card_not_available";
        failed = !outsideLibrary;
      }
    } finally {
      if (current === controller) {
        loading = false;
        clearTimeout(deadline);
      }
    }
  }
  async function openRelated(next: RelatedCard) {
    if (
      bookmarkBusy ||
      bookmarkDraft ||
      playbackBusy ||
      organizationPending ||
      favouritesPending ||
      relationshipPending
    )
      return;
    activeCard = relatedInspectorCard(next);
    detail = null;
    bookmarkBusy = false;
    playbackBusy = false;
    organizationPending = false;
    favouritesPending = false;
    relationshipPending = false;
    sheet.scrollToTop();
    await load();
    sheet.focusClose();
  }
  onMount(() => {
    void load();
    const stop = watchPlayers(
      (fleet) => {
        playerRevision++;
        players = fleet.status === "ready" ? fleet.players : [];
      },
      () => {
        playerRevision++;
        players = [];
      },
    );
    const started = playerRevision;
    void getPlayers()
      .then((fleet) => {
        if (started === playerRevision) players = fleet.status === "ready" ? fleet.players : [];
      })
      .catch(() => {
        /* The stream can recover independently. */
      });
    return () => {
      stop();
      controller?.abort();
      clearTimeout(deadline);
    };
  });
</script>

<Sheet bind:this={sheet} title={shown.title} size="wide" {onclose}>
  <div class="modal-body">
    <header class="overview">
      {#if shown.cover_url}<img
          class="card-cover"
          src={shown.cover_url}
          alt=""
          onerror={(e) => {
            if (shown.digital_cover_url && e.currentTarget.getAttribute("src") === shown.photo_url)
              e.currentTarget.setAttribute("src", shown.digital_cover_url);
          }}
        />{/if}
      <div>
        <p class="kind">
          {shown.kind === "official"
            ? m.card_yoto()
            : shown.kind === "myo"
              ? m.library_myo()
              : m.library_other()}
        </p>
        {#if shown.author}<p>{shown.author}</p>{/if}
        <p class="summary">{m.card_runtime_label()} {cardRuntime(runtime)}</p>
        {#if detail?.contents_available}<p class="summary">
            {m.card_counts({ chapters: String(detail.chapters.length), tracks: String(tracks) })}
          </p>{/if}
      </div>
    </header>
    {#if loading}<p role="status">{m.card_loading()}</p>{/if}
    {#if failed}<Notice tone="error">
        {m.card_load_failed()}
        <Button variant="quiet" label={m.library_retry()} onclick={() => void load()} />
      </Notice>{/if}
    {#if !loading && (detail || !fromPlayer)}
      {#key shown.id}
        <CardPhotoEditor
          card={shown}
          scanCrop={shown.id === card.id ? initialCrop : ""}
          onchange={photoChanged}
        />
      {/key}
    {/if}
    {#if detail && !loading}
      {@const loaded = detail}
      <!-- Play first: players and chapters, then who loves it; the rarer choices fold below. -->
      <CardPlayback
        detail={loaded}
        {players}
        {preferredPlayer}
        externalLocked={bookmarkBusy || relationshipPending}
        onbusy={(value) => (playbackBusy = value)}
      >
        {#snippet children(play, disabled)}
          {#if shown.description}<section class="description" aria-label={m.library_description()}>
              <p>{shown.description}</p>
            </section>{/if}
          <CardChapters detail={loaded} {disabled} onplay={play} />
        {/snippet}
      </CardPlayback>
    {/if}
    {#if outsideLibrary}<p>{m.player_card_outside_library()}</p>{/if}
    {#if !fromPlayer || detail}
      {#key activeCard.id}<CardFavourites
          cardID={activeCard.id}
          onsaved={onfavourites}
          onpending={(value) => (favouritesPending = value)}
        />{/key}
      {@render embargo?.(shown.id)}
      <details class="more">
        <summary>{m.card_more_choices()}</summary>
        {#key activeCard.id}<CardOrganization
            cardID={activeCard.id}
            onsaved={onorganized}
            onpending={(value) => (organizationPending = value)}
          />{/key}
        {#if detail && !loading}
          <CardBookmark
            {detail}
            {players}
            {preferredPlayer}
            disabled={playbackBusy || relationshipPending}
            onbusy={(value) => (bookmarkBusy = value)}
            ondirty={(value) => (bookmarkDraft = value)}
          />
          {#if hasStreams}{#key activeCard.id}<StreamLimitEditor
                cardID={activeCard.id}
              />{/key}{/if}
        {/if}
      </details>
      {#if !loading}{#key activeCard.id}<CardRelationships
            cardID={activeCard.id}
            locked={bookmarkBusy ||
              bookmarkDraft ||
              playbackBusy ||
              organizationPending ||
              favouritesPending}
            onopen={openRelated}
            onpending={(value) => (relationshipPending = value)}
          />{/key}{/if}
    {/if}
    {#if detail && !loading}
      <details class="metadata">
        <summary id="card-metadata-heading">{m.card_metadata()}</summary>
        <p class="hint">{m.library_added_help()}</p>
        <dl>
          {#each rows as row, index (index)}<div>
              <dt>{row.label}</dt>
              <dd>{row.value}</dd>
            </div>{/each}
        </dl>
      </details>
    {/if}
  </div>
</Sheet>

<style>
  .overview {
    display: flex;
    align-items: start;
    gap: 1rem;
    margin-bottom: 0.5rem;
  }
  .overview > div {
    min-width: 0;
  }
  .card-cover {
    display: block;
    width: 110px;
    height: auto;
    border-radius: var(--radius-sm);
    filter: brightness(var(--art-brightness, 1));
  }
  .kind,
  .summary {
    color: var(--text-secondary);
    font-size: 0.85rem;
    margin-block: 0.3rem;
  }
  .description {
    white-space: pre-line;
    overflow-wrap: anywhere;
    margin-block: 0.8rem 1.2rem;
    font-size: 0.95rem;
  }
  .more,
  .metadata {
    margin-top: 1rem;
    border-top: 1px solid var(--border-subtle);
  }
  .more > summary,
  .metadata > summary {
    display: list-item;
    padding-block: 0.75rem;
    font-size: 1.05rem;
    font-weight: 650;
  }
  dl > div {
    display: grid;
    grid-template-columns: minmax(120px, 1fr) minmax(0, 2fr);
    gap: 0.7rem;
    padding-block: 0.5rem;
    border-top: 1px solid var(--border-subtle);
    font-size: 0.85rem;
  }
  dt {
    color: var(--text-secondary);
  }
  dd {
    overflow-wrap: anywhere;
  }
  @media (max-width: 639px) {
    .card-cover {
      width: 84px;
    }
    dl > div {
      grid-template-columns: minmax(90px, 1fr) minmax(0, 1.4fr);
    }
  }
</style>
