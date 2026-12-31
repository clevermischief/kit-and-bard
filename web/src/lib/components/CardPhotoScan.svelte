<script lang="ts">
  import { SvelteSet } from "svelte/reactivity";
  import { onDestroy, untrack } from "svelte";
  import type { LibraryCard } from "../api/types.gen";
  import { fullFace, openPhoto, type Crop } from "../card-scan/photo";
  import { collectionFaces } from "../card-scan/geometry";
  import type { IndexProgress } from "../card-scan/scan-index";
  import { hasSmallGroup, inspectStill } from "../card-scan/still-size";
  import type { ScanRow } from "../card-scan/review";
  import { m } from "../paraglide/messages.js";
  import LiveCardSweep from "./LiveCardSweep.svelte";
  import { liveReview } from "../card-scan/live-review";
  import ScanTap from "./ScanTap.svelte";
  import ScanCoverCamera from "./ScanCoverCamera.svelte";
  import CardInspector from "./CardInspector.svelte";
  import { readerType } from "../card-scan/nfc";
  import Sheet from "./Sheet.svelte";
  import ScanCaptureBar from "./ScanCaptureBar.svelte";
  import ScanPhotoStatus from "./ScanPhotoStatus.svelte";
  import ScanReviewSection from "./ScanReviewSection.svelte";
  import {
    addTapRow,
    createScanIndex,
    hasLiveCamera,
    MAX_SCAN_ROWS,
    pickRowCard,
    processStillRegions,
    removeScanRow,
    searchStillPhoto,
    summarizeScanRows,
    type ScanIndexHandle,
  } from "./card-photo-scan";

  let {
    cards,
    held,
    complete,
    onphoto,
    alreadySelected,
    onclose,
    onselect,
  }: {
    cards: LibraryCard[];
    complete: boolean;
    onphoto: (card: LibraryCard) => void;
    // Embargoed cards: recognised and listed, but not handed to the Library, which hides them.
    held: ReadonlySet<string>;
    alreadySelected: ReadonlySet<string>;
    onclose: () => void;
    onselect: (ids: string[]) => void;
  } = $props();

  const controller = new AbortController();
  const nfc = !!readerType();
  // The live preview needs a camera and a trusted (HTTPS or loopback) page; photos work everywhere.
  const camera = hasLiveCamera();
  // One matching index for photos and the live sweep, prepared as soon as the scanner opens.
  let index = $state.raw<ScanIndexHandle>();
  let progress = $state.raw<IndexProgress>();
  let source: HTMLCanvasElement | null = null;
  let serial = 0;
  let working = $state(false);
  let failed = $state(false);
  let rows = $state<ScanRow[]>([]);
  let preview = $state("");
  let review = $state(false);
  let regions = $state<Crop[]>([]);
  let region = $state("");
  let copyText = $state("");
  let tap = $state<ScanTap>();
  let tapping = $state(false);
  let tapTarget = $state<number | null>(null);
  let coverEmbargoed = $state(false);
  let inspected = $state<LibraryCard | null>(null);
  let inspectedCrop = $state("");
  let sweep = $state<LiveCardSweep>();
  let coverCamera: ScanCoverCamera;
  let smallGroup = $state(false);
  let cropBudgetFull = $state(false);
  let sweeping = $state(false);
  let fronts = $state<string[]>([]);

  const smallRows = new SvelteSet<number>();
  const ignored = new SvelteSet<string>();
  const summary = $derived(summarizeScanRows(rows, cards, held, alreadySelected));
  const sizeHint = $derived(
    smallGroup || rows.some((r) => smallRows.has(r.key) && !r.suggestion && !r.cardID),
  );
  const takePhoto = (card: LibraryCard) => coverCamera.take(card);
  const live = liveReview(
    () => cards,
    () => rows,
    () => ++serial,
    () => {
      cropBudgetFull = true;
    },
  );

  function addTap(card: LibraryCard): "added" | "duplicate" | "dismissed" | "full" {
    const status = addTapRow(rows, ignored, card, () => ++serial);
    if (status === "added") copyText = "";
    return status;
  }

  function inspect(card: LibraryCard, crop = "") {
    inspected = card;
    inspectedCrop = crop;
  }

  function photoChanged(card: LibraryCard) {
    onphoto(card);
    inspected = card;
  }

  function prepare() {
    index?.close();
    fronts = [];
    index = createScanIndex({
      cards,
      held,
      onProgress: (next) => {
        progress = next;
      },
      onFront: (url) => {
        fronts.push(url);
      },
    });
  }

  $effect(() => {
    const current = cards;
    untrack(() => {
      if (current) prepare();
    });
  });

  onDestroy(() => {
    controller.abort();
    index?.close();
    source = null;
  });

  async function loadFile(input: HTMLInputElement) {
    const file = input.files?.[0];
    input.value = "";
    if (!file || working || sweeping || !index) return;
    working = true;
    failed = false;
    smallRows.clear();
    smallGroup = false;
    try {
      const next = await openPhoto(file);
      if (controller.signal.aborted) return;
      source = next;
      preview = next.toDataURL("image/jpeg", 0.86);
      const { outlines, candidates } = inspectStill(next);
      review = false;
      regions = outlines;
      // Waits for every cover: a photo is never searched against part of the library.
      regions = collectionFaces(await searchStillPhoto(index, next), outlines);
      if (controller.signal.aborted) return;
      await readRegions(regions.length ? regions : [fullFace], !regions.length);
      if (!controller.signal.aborted) smallGroup = hasSmallGroup(next, candidates, regions);
    } catch {
      failed = true;
    } finally {
      working = false;
      review = rows.length > 0;
    }
  }

  async function read(crops: Crop[]) {
    if (working || rows.length >= MAX_SCAN_ROWS) return;
    working = true;
    try {
      await readRegions(crops, false, true);
    } catch {
      failed = true;
    } finally {
      working = false;
      review = rows.length > 0;
    }
  }

  async function readRegions(crops: Crop[], wholePhoto: boolean, manual = false) {
    if (!source) return;
    failed = false;
    cropBudgetFull = false;
    copyText = "";
    cropBudgetFull = await processStillRegions({
      source,
      crops,
      wholePhoto,
      manual,
      signal: controller.signal,
      index,
      rows,
      cards,
      ignored,
      smallRows,
      nextKey: () => ++serial,
    });
  }

  function pick(row: ScanRow, id: string) {
    live.edited(row.key);
    copyText = "";
    rows = pickRowCard(rows, row, cards, id);
  }

  // The parent said the card is none of the covers offered: it is not in the library.
  function none(row: ScanRow) {
    live.edited(row.key);
    row.alternatives = [];
    copyText = "";
  }

  function remove(row: ScanRow) {
    if (tapTarget === row.key) tapTarget = null;
    rows = removeScanRow(rows, ignored, row);
    copyText = "";
    if (!rows.length) review = false;
  }

  function clearTap() {
    tapTarget = null;
    tap?.clear();
  }

  function tapRow(row: ScanRow) {
    tapTarget = row.key;
    review = false;
    void tap?.start(false);
  }

  function resolveTap(card: LibraryCard) {
    const key = tapTarget;
    tapTarget = null;
    const row = key === null ? undefined : rows.find((r) => r.key === key);
    if (row) pick(row, card.id);
  }
</script>

<Sheet title={m.scan_cards()} size="page" {onclose}>
  <ScanCoverCamera bind:this={coverCamera} {held} {onphoto} />
  <ScanCaptureBar
    {fronts}
    {camera}
    {nfc}
    {working}
    {sweeping}
    {tapping}
    full={rows.length >= MAX_SCAN_ROWS}
    {preview}
    {review}
    rowCount={rows.length}
    onfile={(input) => void loadFile(input)}
    onlive={() => void sweep?.start()}
    ontap={(many) => {
      tapTarget = null;
      review = false;
      void tap?.start(many);
    }}
    onpaste={() => {
      tapTarget = null;
      tap?.paste();
    }}
    oncleartap={clearTap}
    ontogglereview={() => {
      const show = !review;
      clearTap();
      review = show;
    }}
  />
  <ScanTap
    bind:this={tap}
    {cards}
    {held}
    {complete}
    ontakephoto={takePhoto}
    titles={rows.filter((row) => row.cardID || row.suggestion).map((row) => row.title)}
    full={rows.length >= MAX_SCAN_ROWS}
    added={addTap}
    oninspect={inspect}
    onresolve={resolveTap}
    oncancel={() => {
      tapTarget = null;
    }}
    onactive={(v) => {
      tapping = v;
      review = !v && rows.length > 0;
    }}
  />
  {#if camera && index}
    <LiveCardSweep
      bind:this={sweep}
      {cards}
      {index}
      count={rows.length}
      save={(face, id, key) =>
        id && ignored.has("card:" + id) ? undefined : live.save(face, id, key)}
      onactive={(value) => {
        sweeping = value;
        if (value) copyText = "";
        review = !value && rows.length > 0;
      }}
    />
  {/if}
  <ScanPhotoStatus
    {progress}
    cardsTotal={cards.length}
    {working}
    {sweeping}
    {failed}
    {sizeHint}
    {cropBudgetFull}
    {preview}
    {review}
    {regions}
    full={rows.length >= MAX_SCAN_ROWS}
    onretry={prepare}
    onread={(crops) => void read(crops)}
  />
  {#if review}
    <ScanReviewSection
      {rows}
      {cards}
      {held}
      {nfc}
      bind:coverEmbargoed
      bind:region
      bind:copyText
      count={summary.selection.length}
      busy={working || summary.overLimit}
      embargoed={summary.embargoed}
      overLimit={summary.overLimit}
      oninspect={inspect}
      ontakephoto={takePhoto}
      onpick={pick}
      onnone={none}
      onremove={remove}
      ontap={tapRow}
      onuse={() => onselect(summary.selection)}
    />
  {/if}
  {#if rows.length >= MAX_SCAN_ROWS}<p role="status">{m.scan_limit()}</p>{/if}
  {#if rows.length}<small>{m.scan_session()}</small>{/if}
</Sheet>
{#if inspected}{#key inspected.id}<CardInspector
      card={inspected}
      initialCrop={inspectedCrop}
      onphoto={photoChanged}
      onclose={() => {
        inspected = null;
      }}
    />{/key}{/if}

<style>
  p,
  small {
    color: var(--text-secondary);
    margin-block: 0.6rem;
  }
</style>
