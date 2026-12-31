<script lang="ts">
  import type { HeraldCard } from "../api/types.gen";
  import type { JukeboxSort } from "../jukebox-browse";
  import { m } from "../paraglide/messages.js";
  import Icon from "./Icon.svelte";
  import JukeboxBrowse from "./JukeboxBrowse.svelte";
  import JukeboxCardGrid from "./JukeboxCardGrid.svelte";
  import JukeboxDialog from "./JukeboxDialog.svelte";
  import JukeboxMessage from "./JukeboxMessage.svelte";
  import { noticeIcon, refusalText } from "./jukebox-page-helpers";

  let {
    cards,
    libraryCount,
    sort,
    canPlayControl,
    enabled,
    playingId,
    hasPlayer,
    cardIn,
    showCards,
    browsing,
    compact,
    columns,
    arrows,
    busy,
    resetKey,
    notice,
    onsort,
    onpicks,
    onbrowse,
    onplay,
  }: {
    cards: HeraldCard[];
    libraryCount: number;
    sort: JukeboxSort;
    canPlayControl: boolean;
    enabled: boolean;
    playingId: string;
    hasPlayer: boolean;
    cardIn: boolean;
    showCards: boolean;
    browsing: boolean;
    compact: boolean;
    columns: boolean;
    arrows: boolean;
    busy: string;
    resetKey: string;
    notice: { code: string; at: number } | null;
    onsort: (next: JukeboxSort) => void;
    onpicks: () => void;
    onbrowse: (open: boolean) => void;
    onplay: (card: HeraldCard) => void;
  } = $props();

  let cardGrid = $state<{ turn(direction: 1 | -1): Promise<void> } | null>(null);
  let ends = $state({ start: true, end: true });
</script>

{#snippet feedback()}
  {#if notice}<div class="notice" role="alert">
      <JukeboxMessage icon={noticeIcon(notice.code)} text={refusalText(notice.code)} banner />
    </div>{/if}
{/snippet}
{#snippet browseBar()}
  <JukeboxBrowse
    {sort}
    picks={libraryCount > 0 && canPlayControl}
    {onsort}
    {onpicks}
    onhide={cardIn && !columns && !compact ? () => onbrowse(false) : undefined}
    {ends}
    arrows={!arrows && !compact}
    onturn={(direction) => void cardGrid?.turn(direction)}
  />
{/snippet}
{#snippet shelf(away: boolean)}
  <JukeboxCardGrid
    bind:this={cardGrid}
    bind:ends
    {cards}
    {away}
    {compact}
    rail={compact || arrows ? (columns ? "bottom" : "side") : ""}
    columns={columns ? 4 : 0}
    playing={playingId}
    {enabled}
    {busy}
    {resetKey}
    {onplay}
  />
{/snippet}

{#if compact && browsing && hasPlayer && canPlayControl}
  <JukeboxDialog full title={m.jukebox_page_cards()} onclose={() => onbrowse(false)}>
    {@render browseBar()}
    {@render shelf(false)}
    {@render feedback()}
  </JukeboxDialog>
{:else}
  {@render feedback()}
  {#if !compact}
    {#if showCards}
      {@render browseBar()}
    {:else}
      <button type="button" class="more-cards" onclick={() => onbrowse(true)}>
        <Icon name="library" size="1.4rem" />{m.jukebox_page_more_cards()}
      </button>
    {/if}
    {@render shelf(!showCards)}
  {/if}
{/if}

<style>
  .more-cards {
    display: flex;
    align-items: center;
    justify-content: center;
    gap: 0.6rem;
    min-height: 3.5rem;
    padding: 0.5rem 1.25rem;
    border: 2px solid var(--accent-kit);
    border-radius: var(--radius-lg);
    background: var(--bg-surface);
    color: var(--text-primary);
    font-size: 1.1rem;
    font-weight: 700;
    cursor: pointer;
    touch-action: manipulation;
  }
  .more-cards:focus-visible {
    outline: 3px solid var(--accent-bard);
    outline-offset: 2px;
  }
  .notice {
    position: absolute;
    top: 0.75rem;
    left: 50%;
    transform: translateX(-50%);
    z-index: 3;
    width: min(32rem, calc(100vw - 2rem));
  }
</style>
