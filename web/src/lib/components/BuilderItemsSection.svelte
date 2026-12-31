<script lang="ts">
  import { onMount, setContext } from "svelte";
  import type { StudioMediaItem } from "../api/types.gen";
  import { fits, type CopiedTitle } from "../builder-copies.svelte";
  import { FetchQueue } from "../builder-fetch.svelte";
  import { FitQueue } from "../builder-fit.svelte";
  import { fromFile, needsFit } from "../fit";
  import { localSeconds } from "../kept-audio";
  import { isOwnCover } from "../builder-covers";
  import { getCardLibrary } from "../builder-library";
  import type { BuilderSession } from "../builder-session.svelte";
  import { m } from "../paraglide/messages.js";
  import type { DetailsTarget } from "../service-details";
  import type { PickedStream } from "../service-picker";
  import { openMedia } from "../studio-media";
  import { FIT, type FitContext } from "../fit-context";
  import { moveSteps } from "../drag-order";
  import { RowDrag } from "../drag-order.svelte";
  import BuilderAddSheet from "./BuilderAddSheet.svelte";
  import BuilderDropZone from "./BuilderDropZone.svelte";
  import BuilderFetchJobs from "./BuilderFetchJobs.svelte";
  import BuilderFitJobs from "./BuilderFitJobs.svelte";
  import BuilderItemRow from "./BuilderItemRow.svelte";
  import BuilderRecordButton from "./BuilderRecordButton.svelte";
  import BuilderTidy from "./BuilderTidy.svelte";
  import Button from "./Button.svelte";
  import CardLibrary from "./CardLibrary.svelte";
  import Notice from "./Notice.svelte";
  import ServicePicker from "./ServicePicker.svelte";
  import StudioFiles from "./StudioFiles.svelte";

  const AVAILABLE_POLL = 3000;

  let {
    session,
    editing,
    fitting = false,
    fetching = false,
    headingId,
  }: {
    session: BuilderSession;
    editing: boolean;
    fitting?: boolean; // the server can cut a file too long or too big for one track
    fetching?: boolean; // the server can fetch a file from a web address
    headingId: string;
  } = $props();

  let refused = $state<string[]>([]);
  let picking = $state(false),
    adding = $state(false),
    keptFiles = $state(false),
    fromService = $state(false);
  let available = $state(false),
    indexing = $state(false);
  let availableTimer: ReturnType<typeof setTimeout> | undefined,
    mounted = true;
  // One chapter is open at a time, so the list stays short on a phone.
  let open = $state(0),
    list = $state<HTMLOListElement>();
  const drag = new RowDrag(
    () => list,
    (from, to) => {
      for (const step of moveSteps(from, to)) session.move(step.index, step.by);
    },
  );
  // A stream chapter added without its address opens, because the address is typed there.
  // Row keys only grow, so a key above the highest one seen is a row just added.
  let newest = 0;
  $effect(() => {
    let top = newest;
    for (const row of session.rows) {
      if (row.key <= newest) continue;
      top = Math.max(top, row.key);
      if (row.item.stream && !row.item.stream.url && row.tracks.length === 0) open = row.key;
    }
    newest = top;
  });

  const mb = $derived(Math.floor(session.limits.upload_bytes / (1 << 20)));
  const copying = $derived(session.copying);
  const copyUnderWay = $derived(copying.done + copying.failed < copying.total);

  // checkAvailable finds whether there is anything to add from the card library, asking
  // again while the server reads the household's own cards.
  async function checkAvailable() {
    clearTimeout(availableTimer);
    try {
      const library = await getCardLibrary();
      available = library.cards.length > 0 || library.uploads.length > 0;
      indexing = library.indexing;
    } catch {
      /* the button stays off */
    }
    if (mounted && indexing && !available)
      availableTimer = setTimeout(() => void checkAvailable(), AVAILABLE_POLL);
  }

  // A file too long or too big for one track is kept in Studio files and looked over before
  // the server cuts it; a chapter that turned out too long asks through the context.
  const fit = new FitQueue();
  setContext<FitContext>(FIT, {
    offered: () => fitting,
    cut: (file, replaces) => fit.take([file], replaces),
  });
  const madeOnly = $derived(
    session.rows.some((row) => fromFile(row.item.copy) && !row.item.audio) &&
      !session.rows.some((row) => row.item.copy && !fromFile(row.item.copy) && !row.item.audio),
  );

  async function addFiles(files: File[]) {
    if (!fitting) {
      refused = await session.addFiles(files);
      return;
    }
    const { plain, big } = await fit.sort(files, session.limits);
    refused = plain.length > 0 ? await session.addFiles(plain) : [];
    fit.take(big);
  }

  // addKept adds an audio file kept in Your files as a chapter, uploaded again. One
  // too big or too long is cut where it lies instead.
  async function addKept(item: StudioMediaItem) {
    try {
      if (fitting && item.bytes > session.limits.upload_bytes) return fit.takeKept(item);
      const file = await openMedia(item);
      if (fitting && needsFit(file.size, await localSeconds(file), session.limits))
        return fit.takeKept(item);
      refused = await session.addFiles([file]);
    } catch {
      refused = [item.name];
    }
  }

  // A file the browser may not download is fetched by the server into Your files,
  // and goes on as a kept file does once it is there.
  const fetches = new FetchQueue((item) => void addKept(item));
  // Files are on their way that loading the page again would stop.
  const underWay = () =>
    fit.jobs.some((job) => job.state === "keeping") ||
    fetches.jobs.some((job) => job.state !== "failed");

  // addPicked adds a title picked from a connected service as stream chapters. It
  // goes in whole or not at all, and answers which.
  function addPicked(streams: PickedStream[]): boolean {
    if (streams.length === 0 || session.rows.length + streams.length > session.limits.max_items)
      return false;
    for (const stream of streams) session.addStream(stream.url, stream.title, stream.format);
    return true;
  }

  // addCopy starts copying a title from a connected service onto new chapters. It
  // answers whether there was room; the server's code is thrown to the picker.
  async function addCopy(title: CopiedTitle): Promise<boolean> {
    if (!fits(title, session.rows.length, session.limits)) return false;
    await session.addCopied(title);
    return true;
  }

  // detailsTarget is what a connected title's details would fill in or replace. A
  // ready-made cover was drawn for a new card, so only a picture of the parent's own counts.
  const detailsTarget = $derived<DetailsTarget>({
    editing,
    fresh: !editing && session.rows.length === 0,
    has: {
      title: session.title.trim() !== "",
      description: session.description.trim() !== "",
      cover: editing || isOwnCover(session.cover),
    },
    onuse: (details, item) => void session.details.use(details, item),
  });

  onMount(() => {
    void checkAvailable();
    return () => {
      mounted = false;
      clearTimeout(availableTimer);
      fit.close();
      fetches.close();
    };
  });
</script>

<section class="items" aria-labelledby={headingId}>
  <h4 id={headingId}>{m.builder_items_heading()}</h4>
  {#if session.rows.length === 0}<p class="hint">{m.builder_items_empty()}</p>{/if}
  <BuilderTidy {session} />
  <ol bind:this={list}>
    {#each session.rows as row, i (row.key)}
      <BuilderItemRow
        {session}
        {row}
        {drag}
        index={i}
        last={i === session.rows.length - 1}
        open={open === row.key}
        ontoggle={(on) => (open = on ? row.key : 0)}
      />
    {/each}
  </ol>
  <BuilderDropZone onfiles={addFiles} />
  <div class="add">
    <BuilderRecordButton {session} converts={fitting} busy={underWay} onfiles={addFiles} />
    <Button
      variant="quiet"
      icon="plus"
      label={m.builder_add_more()}
      pressed={adding}
      onclick={() => (adding = true)}
    />
  </div>
  {#if adding}
    <BuilderAddSheet
      {session}
      {available}
      {indexing}
      {fetching}
      onrefused={(names) => (refused = names)}
      onfetch={(address) => fetches.take(address)}
      onreuse={() => (picking = true)}
      onfiles={() => (keptFiles = true)}
      onservice={() => (fromService = true)}
      onclose={() => (adding = false)}
    />
  {/if}
  {#if refused.length}<Notice tone="warn">
      {m.builder_refused({ mb, names: refused.join(", ") })}
    </Notice>{/if}
  {#if session.uploading}<Notice>{m.builder_keep_open()}</Notice>{/if}
  <BuilderFetchJobs {fetches} onstream={(address) => session.addStream(address)} />
  <BuilderFitJobs {fit} {session} />
  {#if copyUnderWay}<Notice>
      {madeOnly
        ? m.builder_fit_note({ n: copying.done + 1, total: copying.total })
        : m.builder_copy_note({ n: copying.done + 1, total: copying.total })}
    </Notice>{/if}
  {#if keptFiles}<StudioFiles
      mode="audio"
      onpick={(item) => void addKept(item)}
      onclose={() => (keptFiles = false)}
    />{/if}
  {#if fromService}<ServicePicker
      titleMax={session.limits.title_max}
      onpick={addPicked}
      ontitle={(item) => session.details.added(item)}
      onclose={() => (fromService = false)}
      details={detailsTarget}
      copy={{ limits: session.limits, loudnorm: session.loudnorm, oncopy: addCopy }}
    />{/if}
  {#if picking}
    <CardLibrary
      limits={session.limits}
      mode="add"
      onaddtrack={(_, t) => session.addLibraryTrack(t)}
      onaddcard={(c) => session.addCard(c)}
      onaddupload={(a) => session.addAudio(a)}
      onclose={() => (picking = false)}
    />
  {/if}
</section>

<style>
  .items {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: 0.6rem;
  }
  h4 {
    font-family: var(--font-heading);
    font-size: 1.05rem;
    font-weight: 700;
  }
  .hint {
    color: var(--text-secondary);
    font-size: 0.85rem;
    font-weight: 400;
  }
  ol {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: 0.6rem;
    list-style: none;
    padding: 0;
    margin: 0;
  }
  .add {
    display: flex;
    flex-wrap: wrap;
    gap: 0.5rem;
  }
</style>
