<script lang="ts">
  import { onDestroy, tick } from "svelte";
  import { listenForCards, referenceID, type TagRead } from "../card-scan/nfc";
  import type { LibraryCard } from "../api/types.gen";
  import { m } from "../paraglide/messages.js";
  import NfcPassTrial from "./NfcPassTrial.svelte";
  import Icon from "./Icon.svelte";
  import Button from "./Button.svelte";
  import ScanMissingCard from "./ScanMissingCard.svelte";
  import ScanCardArt from "./ScanCardArt.svelte";
  type Addition = "added" | "duplicate" | "dismissed" | "full";
  let {
    cards,
    held,
    complete,
    added,
    oninspect,
    ontakephoto,
    onactive,
    onresolve,
    oncancel,
    titles,
    full,
  }: {
    cards: LibraryCard[];
    held: ReadonlySet<string>;
    complete: boolean;
    added: (card: LibraryCard) => Addition;
    oninspect: (card: LibraryCard) => void;
    ontakephoto: (card: LibraryCard) => void;
    onactive: (active: boolean) => void;
    onresolve?: (card: LibraryCard) => void;
    oncancel?: () => void;
    titles: string[];
    full: boolean;
  } = $props();
  let session: AbortController | undefined;
  let many = $state(false),
    active = $state(false),
    pasting = $state(false),
    raw = $state(""),
    message = $state("");
  let lastID = $state(""),
    missingID = $state("");
  const last = $derived(cards.find((card) => card.id === lastID));
  let recent = $state<HTMLOListElement>();
  let trial = $state<NfcPassTrial>(),
    readerReady = $state(false);
  let readIssue = $state(false);
  let sawTag = false,
    waitTimer: ReturnType<typeof setTimeout> | undefined;
  let waiting = $state<"" | "first" | "next">("");

  function clearWait() {
    clearTimeout(waitTimer);
    waiting = "";
  }

  function scheduleWait() {
    clearWait();
    if (!readerReady || (sawTag && !many)) return;
    // Silence is only a positioning hint. It never creates a read or changes the review.
    waitTimer = setTimeout(() => {
      waiting = sawTag ? "next" : "first";
    }, 5000);
  }

  function disarm() {
    clearWait();
    readIssue = false;
    trial?.finish();
    readerReady = false;
    session?.abort();
    session = undefined;
    active = false;
    onactive(false);
  }
  export function clear() {
    disarm();
    trial?.clear();
    message = "";
    lastID = "";
    missingID = "";
    pasting = false;
    raw = "";
  }
  async function updateList() {
    await tick();
    if (recent) recent.scrollTop = recent.scrollHeight;
    if (full && active && many) disarm();
  }

  function addContinuousRead(card: LibraryCard) {
    const outcome = added(card);
    trial?.observe(outcome === "added" || outcome === "duplicate" ? card.id : undefined);
    if (outcome === "full") {
      message = m.scan_limit();
      disarm();
      return;
    }
    const feedback = {
      added: m.scan_added_title,
      duplicate: m.scan_seen_title,
      dismissed: m.scan_dismissed_title,
    };
    message = feedback[outcome]({ title: card.title });
    if (outcome === "added") void updateList();
  }

  function report(result: TagRead, pasted = false) {
    readIssue = true;
    lastID = "";
    missingID = "";
    if ("error" in result) {
      trial?.observe();
      const errors = {
        empty: m.scan_tag_empty,
        unreadable: m.scan_tag_unreadable,
        unsupported: m.scan_tag_unsupported,
      };
      message = errors[result.error]();
      if (!many && result.error !== "unreadable") oncancel?.();
      return;
    }
    const card = cards.find((card) => card.id === result.id && (!pasted || !held.has(card.id)));
    if (!card) {
      trial?.observe();
      if (complete) {
        missingID = result.id;
        message = "";
      } else message = m.scan_library_incomplete({ id: result.id });
      if (!many) oncancel?.();
      return;
    }
    readIssue = false;
    lastID = card.id;
    if (many) addContinuousRead(card);
    else {
      message = held.has(card.id) ? m.scan_held_title({ title: card.title }) : card.title;
      onresolve?.(card);
    }
  }
  export function paste() {
    clear();
    many = false;
    pasting = true;
  }
  function submit(event: SubmitEvent) {
    event.preventDefault();
    const id = referenceID(raw.trim());
    raw = "";
    report(id ? { id } : { error: "unsupported" }, true);
  }

  function tagRead(result: TagRead) {
    sawTag = true;
    // A transient read error can be retried by lifting the card while the same reader listens.
    if (!many && ("id" in result || result.error !== "unreadable")) disarm();
    report(result);
    scheduleWait();
  }

  export async function start(continuous: boolean) {
    clear();
    many = continuous;
    sawTag = false;
    const current = new AbortController();
    session = current;
    active = true;
    onactive(true);
    message = m.scan_hold_phone();
    try {
      await listenForCards(current.signal, (result) => {
        if (!current.signal.aborted) tagRead(result);
      });
      if (current.signal.aborted) return;
      readerReady = true;
      scheduleWait();
    } catch (error) {
      if (current.signal.aborted) return;
      disarm();
      oncancel?.();
      readIssue = true;
      message =
        error instanceof DOMException && error.name === "NotAllowedError"
          ? m.scan_nfc_denied()
          : m.scan_nfc_off();
    }
  }
  onDestroy(() => {
    clearTimeout(waitTimer);
    session?.abort();
  });
  function pause() {
    if (!active) return;
    disarm();
    oncancel?.();
    missingID = "";
    lastID = "";
    message = m.scan_nfc_paused();
  }
</script>

<svelte:document
  onvisibilitychange={() => {
    if (document.hidden) pause();
  }}
/>
<svelte:window onpagehide={pause} />
{#if pasting}<form onsubmit={submit}>
    <label>
      {m.scan_paste()}<input
        type="text"
        bind:value={raw}
        maxlength="2048"
        autocomplete="off"
        spellcheck={false}
      />
    </label><button disabled={!raw}>{m.scan_identify()}</button>
  </form>{/if}
{#if active || message || missingID}
  <div
    class="result"
    class:outside={!!missingID}
    class:attention={!missingID && (readIssue || waiting === "first")}
  >
    {#if last && (last.cover_url || last.photo_url)}<div class="art">
        <ScanCardArt card={last} />
      </div>{/if}
    <div class="feedback">
      {#if missingID}
        {#key missingID}<ScanMissingCard id={missingID} />{/key}
      {:else}
        <div class="status-line">
          {#if waiting === "first"}<Icon name="phone" />{:else if readIssue}<Icon
              name="alert"
            />{/if}
          <p role="status">{waiting === "first" ? m.scan_nfc_no_tag_yet() : message}</p>
        </div>
      {/if}
      <p class="next-hint" role="status">{waiting === "next" ? m.scan_nfc_next_wait() : ""}</p>
      {#if active && many}<small>{m.scan_batch_count({ n: titles.length })}</small>{/if}
      {#if !many && last && !held.has(last.id)}
        {@const card = last}
        <div class="card-actions">
          <button onclick={() => oninspect(card)}>{m.scan_open_details()}</button>
          {#if card.kind === "myo"}<Button
              icon="camera"
              iconOnly
              label={m.scan_photograph_cover({ title: card.title })}
              onclick={() => ontakephoto(card)}
            />{/if}
        </div>
      {/if}
    </div>
    {#if active}<button onclick={pause}>{m.scan_stop_tap()}</button>{/if}
  </div>
{/if}
<NfcPassTrial bind:this={trial} listening={readerReady && many} />
{#if active && many && titles.length}
  <ol bind:this={recent}>
    {#each titles as title, index (index)}<li>{title}</li>{/each}
  </ol>
{/if}

<style>
  ol {
    max-height: 10rem;
    overflow: auto;
    padding-inline-start: 2.25rem;
    color: var(--text-primary);
  }
  li {
    padding-block: 0.2rem;
  }
  .result,
  form {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 0.8rem;
    padding: 1rem;
    margin: 0.75rem 0;
    background: var(--bg-surface-raised);
    border-radius: var(--radius-sm);
  }
  .result {
    border-inline-start: 0.25rem solid transparent;
  }
  .result.attention {
    border-inline-start-color: var(--status-warn);
  }
  .result.outside {
    border-inline-start-color: var(--status-error);
  }
  .art {
    display: grid;
    grid-auto-flow: column;
    grid-auto-columns: 3rem;
    gap: 0.35rem;
  }
  .card-actions {
    display: flex;
    align-items: center;
    gap: 0.4rem;
    margin-top: 0.4rem;
  }
  .status-line {
    display: flex;
    align-items: baseline;
    gap: 0.5rem;
    color: var(--status-warn);
  }
  .feedback {
    min-width: 0;
  }
  .next-hint {
    color: var(--text-secondary);
    font-weight: 400;
  }
  .next-hint:not(:empty) {
    margin-top: 0.25rem;
  }
  p {
    margin: 0;
    color: var(--text-primary);
    font-weight: 600;
  }
  small {
    color: var(--text-secondary);
  }
  button,
  input {
    min-height: var(--hit-target);
    padding: 0.4rem 0.65rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-sm);
  }
  label {
    display: grid;
    gap: 0.15rem;
    flex: 1;
  }
  input {
    min-width: 0;
    width: 100%;
  }
</style>
