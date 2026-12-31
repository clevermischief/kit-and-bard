<script lang="ts">
  // Record, beside the other ways to add audio. Only Studio's own page is served
  // with leave to use the microphone, so a page the parent reached from another part of
  // the app saves the draft and loads again here before it records.
  import { onMount, tick } from "svelte";
  import type { BuilderSession } from "../builder-session.svelte";
  import { m } from "../paraglide/messages.js";
  import { markRecord, pageMayRecord, recordType, takeRecordMark } from "../recording";
  import { browserDevice, browserRecords, canRecord, loadedAddress } from "../recording.svelte";
  import BuilderRecord from "./BuilderRecord.svelte";
  import Button from "./Button.svelte";

  let {
    session,
    converts,
    busy,
    onfiles,
  }: {
    session: BuilderSession;
    converts: boolean; // the server makes an MP3 of a recording
    busy: () => boolean; // files are on their way that a reload would stop
    onfiles: (files: File[]) => Promise<void>;
  } = $props();
  const type = $derived(canRecord() ? recordType(browserRecords, converts) : null);
  let open = $state(false),
    wait = $state(false),
    loading = $state(false);

  async function record() {
    wait = false;
    if (pageMayRecord(loadedAddress())) {
      open = true;
      return;
    }
    if (busy() || session.uploading) {
      wait = true;
      return;
    }
    loading = true;
    await session.flush();
    await tick(); // a new card's address names its draft once it is saved
    if (session.saveError) {
      loading = false; // the editor says the draft was not saved; nothing is thrown away
      return;
    }
    try {
      markRecord(sessionStorage, Date.now());
    } catch {
      /* the page loads again all the same, and Record is one more tap */
    }
    location.reload();
  }

  onMount(() => {
    try {
      if (takeRecordMark(sessionStorage, Date.now()) && type && pageMayRecord(loadedAddress()))
        open = true;
    } catch {
      /* no mark to read */
    }
  });
</script>

{#if type}
  <Button
    variant="quiet"
    icon="mic"
    label={m.builder_record()}
    pressed={open}
    pending={loading}
    onclick={() => void record()}
  />
  {#if wait}<p class="wait" role="status">{m.builder_record_wait()}</p>{/if}
  {#if open}
    <BuilderRecord
      {session}
      {type}
      device={browserDevice()}
      {converts}
      {onfiles}
      onclose={() => (open = false)}
    />
  {/if}
{/if}

<style>
  .wait {
    flex-basis: 100%;
    color: var(--text-secondary);
    font-size: 0.9rem;
  }
</style>
