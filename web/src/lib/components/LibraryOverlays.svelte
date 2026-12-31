<script lang="ts">
  import type {
    Annotation,
    AnnotationSummary,
    Annotations,
    LibraryCard,
    LibraryView,
    ListenerCard,
    ListenerOverview,
  } from "../api/types.gen";
  import CardEmbargoEditor from "./CardEmbargoEditor.svelte";
  import CardInspector from "./CardInspector.svelte";
  import LibraryPicksSheet from "./LibraryPicksSheet.svelte";

  let {
    report,
    annotations,
    annotationMap,
    listeners,
    bulkBusy,
    picksOpen,
    selectedCard,
    onclosepicks,
    onopen,
    oncloseinspector,
    onphoto,
    onorganized,
    onfavourites,
    onbusy,
    onrefresh,
  }: {
    report: LibraryView | null;
    annotations: Annotations | null;
    annotationMap: ReadonlyMap<string, AnnotationSummary>;
    listeners: ListenerOverview | null;
    bulkBusy: boolean;
    picksOpen: boolean;
    selectedCard: LibraryCard | null;
    onclosepicks: () => void;
    onopen: (card: LibraryCard) => void;
    oncloseinspector: () => void;
    onphoto: (next: LibraryCard) => void;
    onorganized: (value: Annotation) => void;
    onfavourites: (value: ListenerCard) => void;
    onbusy: (value: boolean) => void;
    onrefresh: (value: LibraryView, id: string) => void;
  } = $props();
</script>

{#if picksOpen && report && annotations}<LibraryPicksSheet
    source={{ cards: report.cards, summaries: annotationMap, listeners }}
    onclose={onclosepicks}
    onopen={(card) => {
      onclosepicks();
      onopen(card);
    }}
  />{/if}
{#if selectedCard}{#key selectedCard.id}<CardInspector
      {onphoto}
      embargo={cardEmbargo}
      card={selectedCard}
      onclose={oncloseinspector}
      {onorganized}
      {onfavourites}
    />{/key}{/if}

{#snippet cardEmbargo(id: string)}
  {@const gift = report?.memberships?.find((member) => member.id === id)}
  {@const held = report?.quarantined.find((entry) => entry.gift.id === id)}
  {#if gift}{#key JSON.stringify(gift)}
      <CardEmbargoEditor
        {gift}
        enabled={report?.quarantine_enabled === true}
        expected={held?.reveal_at ?? -2}
        initialDate={held?.reveal_date ?? ""}
        disabled={bulkBusy}
        {onbusy}
        onrefresh={(value) => onrefresh(value, id)}
      />
    {/key}{/if}
{/snippet}
