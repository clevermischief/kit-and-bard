<script lang="ts">
  import { onDestroy, onMount } from "svelte";
  import { m } from "../paraglide/messages.js";
  import { record } from "../api";
  import { isPhotoURL } from "../artwork";
  import type { LibraryCard } from "../api/types.gen";
  import { openPhoto, canvas, cropPhoto, type Crop } from "../card-scan/photo";
  import ScanPhotoCrop from "./ScanPhotoCrop.svelte";
  let {
    card,
    scanCrop = "",
    initialFile,
    oncancel,
    onchange,
  }: {
    card: LibraryCard;
    scanCrop?: string;
    initialFile?: File;
    oncancel?: () => void;
    onchange: (card: LibraryCard) => void;
  } = $props();
  let open = $state(false),
    busy = $state(false),
    status = $state(""),
    preview = $state("");
  let source: HTMLCanvasElement | null = null,
    picker = $state<HTMLInputElement>(),
    camera = $state<HTMLInputElement>();
  const controller = new AbortController();
  onMount(() => {
    if (initialFile) void load(initialFile);
  });
  onDestroy(() => {
    controller.abort();
    source = null;
  });
  const digital = $derived(
    card.digital_cover_url ?? (card.cover_url === card.photo_url ? "" : card.cover_url),
  );
  function show(image: HTMLCanvasElement) {
    source = image;
    preview = image.toDataURL("image/jpeg", 0.83);
  }
  async function load(file?: Blob) {
    if (!file) return;
    busy = true;
    status = "";
    try {
      const image = await openPhoto(file);
      if (!controller.signal.aborted) show(image);
    } catch {
      status = m.photo_invalid();
    } finally {
      busy = false;
    }
  }
  async function fromScan() {
    if (!scanCrop.startsWith("data:image/jpeg;base64,")) return;
    const bytes = Uint8Array.from(atob(scanCrop.slice(scanCrop.indexOf(",") + 1)), (c) =>
      c.charCodeAt(0),
    );
    await load(new Blob([bytes], { type: "image/jpeg" }));
  }
  function rotate() {
    if (!source) return;
    const ctx = canvas(source.height, source.width);
    ctx.translate(ctx.canvas.width, 0);
    ctx.rotate(Math.PI / 2);
    ctx.drawImage(source, 0, 0);
    show(ctx.canvas);
  }
  function saveCrop(crops: Crop[]) {
    if (!source || !crops[0] || busy) return;
    const face = cropPhoto(source, crops[0]);
    const scale = Math.min(1, 640 / Math.max(face.width, face.height));
    const ctx = canvas(face.width * scale, face.height * scale);
    ctx.drawImage(face, 0, 0, ctx.canvas.width, ctx.canvas.height);
    void change("save", ctx.canvas.toDataURL("image/jpeg", 0.82).split(",")[1]);
  }
  async function change(action: "save" | "delete" | "digital" | "photo", jpeg?: string) {
    busy = true;
    status = "";
    try {
      const response = await fetch("/api/v1/cards/" + encodeURIComponent(card.id) + "/photo", {
        method: "PUT",
        credentials: "same-origin",
        headers: { "Content-Type": "application/json" },
        signal: AbortSignal.any([controller.signal, AbortSignal.timeout(20000)]),
        body: JSON.stringify({ action, previous: card.photo_url ?? "", jpeg }),
      });
      if (response.status === 409) {
        status = m.photo_conflict();
        return;
      }
      if (!response.ok) throw new Error("photo_failed");
      const url = record(await response.json())["url"];
      if (typeof url !== "string" || (url !== "" && !isPhotoURL(url)))
        throw new Error("invalid_response");
      const next = { ...card, cover_url: action === "digital" || !url ? digital : url };
      if (url) {
        next.photo_url = url;
        next.digital_cover_url = digital;
      } else {
        delete next.photo_url;
        delete next.digital_cover_url;
      }
      onchange(next);
      source = null;
      preview = "";
      status = m.photo_saved();
    } catch {
      if (!controller.signal.aborted) status = m.photo_failed();
    } finally {
      busy = false;
    }
  }
  function pick(input?: HTMLInputElement) {
    if (!input) return;
    const file = input.files?.[0];
    input.value = "";
    void load(file);
  }
</script>

{#snippet controls()}
  <input
    class="sr-only"
    type="file"
    tabindex="-1"
    accept="image/*"
    bind:this={picker}
    aria-label={m.scan_choose()}
    onchange={() => pick(picker)}
  />
  <input
    class="sr-only"
    type="file"
    tabindex="-1"
    accept="image/*"
    capture="environment"
    bind:this={camera}
    aria-label={m.scan_take()}
    onchange={() => pick(camera)}
  />
  {#if !preview}
    {#if card.photo_url && !initialFile}<img
        class="saved"
        src={card.photo_url}
        alt={m.photo_front()}
      />{/if}
    <div class="actions">
      <button disabled={busy} onclick={() => camera?.click()}>{m.scan_take()}</button><button
        disabled={busy}
        onclick={() => picker?.click()}
      >
        {m.scan_choose()}
      </button>
      {#if scanCrop}<button disabled={busy} onclick={fromScan}>{m.photo_scan_crop()}</button>{/if}
      {#if card.photo_url && !initialFile}
        <button
          disabled={busy}
          onclick={() => void change(card.cover_url === card.photo_url ? "digital" : "photo")}
        >
          {card.cover_url === card.photo_url ? m.photo_use_digital() : m.photo_use_front()}
        </button>
        <button disabled={busy} onclick={() => void change("delete")}>{m.photo_remove()}</button>
      {/if}
    </div>
  {:else}
    <button disabled={busy} onclick={rotate}>{m.photo_rotate()}</button>
    {#key preview}<ScanPhotoCrop
        {preview}
        regions={[]}
        {busy}
        onread={saveCrop}
        label={m.photo_save({ title: card.title })}
      />{/key}
    <button
      disabled={busy}
      onclick={() => {
        if (oncancel) oncancel();
        else {
          source = null;
          preview = "";
        }
      }}
    >
      {m.photo_cancel()}
    </button>
  {/if}
  {#if status}<p role="status">{status}</p>{/if}
{/snippet}
{#if initialFile}
  {@render controls()}
{:else}
  <details bind:open>
    <summary>{card.photo_url ? m.photo_manage() : m.photo_add()}</summary>
    {#if open}{@render controls()}{/if}
  </details>
{/if}

<style>
  details {
    padding-block: 0.55rem;
    border-top: 1px solid var(--border-subtle);
  }
  summary,
  button {
    min-height: var(--hit-target);
    padding: 0.6rem;
    cursor: pointer;
  }
  .actions {
    display: flex;
    gap: 0.45rem;
    flex-wrap: wrap;
  }
  button {
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-sm);
  }
  .saved {
    display: block;
    width: 6rem;
    height: 9rem;
    object-fit: contain;
    margin: 0.5rem;
  }
</style>
