<script lang="ts">
  import type { LibraryCard } from "../api/types.gen";
  import { saleText, type ScanRow } from "../card-scan/review";
  import { m } from "../paraglide/messages.js";
  import ScanReview from "./ScanReview.svelte";

  let {
    rows,
    cards,
    held,
    nfc,
    coverEmbargoed = $bindable(),
    region = $bindable(),
    copyText = $bindable(),
    count,
    busy,
    embargoed,
    overLimit,
    oninspect,
    ontakephoto,
    onpick,
    onnone,
    onremove,
    ontap,
    onuse,
  }: {
    rows: ScanRow[];
    cards: LibraryCard[];
    held: ReadonlySet<string>;
    nfc: boolean;
    coverEmbargoed: boolean;
    region: string;
    copyText: string;
    count: number;
    busy: boolean;
    embargoed: number;
    overLimit: boolean;
    oninspect: (card: LibraryCard, crop?: string) => void;
    ontakephoto: (card: LibraryCard) => void;
    onpick: (row: ScanRow, id: string) => void;
    onnone: (row: ScanRow) => void;
    onremove: (row: ScanRow) => void;
    ontap: (row: ScanRow) => void;
    onuse: () => void;
  } = $props();

  async function copy() {
    const text = saleText(rows, m.scan_untitled());
    copyText = text;
    try {
      await navigator.clipboard.writeText(text);
    } catch {
      /* The selectable text is the fallback on plain HTTP. */
    }
  }
</script>

<ScanReview
  {oninspect}
  {ontakephoto}
  {rows}
  {cards}
  {held}
  {nfc}
  {coverEmbargoed}
  bind:region
  {count}
  {busy}
  {onpick}
  {onnone}
  {onremove}
  {ontap}
  {onuse}
  oncopy={() => void copy()}
/>
{#if embargoed}<div class="embargo-bar">
    <p role="status">{m.scan_embargoed_note({ n: embargoed })}</p>
    <label class="check">
      <input type="checkbox" bind:checked={coverEmbargoed} />{m.scan_cover_embargoed()}
    </label>
  </div>{/if}
{#if overLimit}<p role="status">{m.scan_limit()}</p>{/if}
{#if copyText}<textarea readonly aria-label={m.scan_copy()} value={copyText}></textarea>{/if}

<style>
  p {
    color: var(--text-secondary);
    margin-block: 0.6rem;
  }
  textarea {
    width: 100%;
    min-height: 5rem;
  }
  .embargo-bar {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.5rem 1rem;
  }
  .embargo-bar .check {
    display: inline-flex;
    align-items: center;
    gap: 0.4rem;
    min-height: var(--hit-target);
    font-size: 0.9rem;
    color: var(--text-primary);
  }
</style>
