<script lang="ts">
  // What an open chapter shows under its row: the label the player shows, order and
  // removal, where its audio stands, Listen, its tracks and the ways to add one. A stream
  // chapter takes its address and is checked as the player would fetch it.
  import { m } from "../paraglide/messages.js";
  import type { BuilderSession, Row } from "../builder-session.svelte";
  import { canRetry, rowStatus } from "../builder-row-status";
  import Button from "./Button.svelte";
  import BuilderListen from "./BuilderListen.svelte";
  import BuilderMadeFrom from "./BuilderMadeFrom.svelte";
  import { fromFile } from "../fit";
  import BuilderCutOffer from "./BuilderCutOffer.svelte";
  import BuilderStream from "./BuilderStream.svelte";
  import BuilderTrackRow from "./BuilderTrackRow.svelte";
  import ServicePicker from "./ServicePicker.svelte";
  import type { PickedStream } from "../service-picker";
  import type { CopiedTitle } from "../builder-copies.svelte";
  import { trackCount } from "../builder-tracks";

  let {
    session,
    row,
    index,
    last,
  }: { session: BuilderSession; row: Row; index: number; last: boolean } = $props();
  const n = $derived(index + 1);
  const id = $props.id();
  const status = $derived(rowStatus(row));
  // label keeps at most label_max characters, counted as the server counts them (code
  // points), so an emoji is one character here as there.
  function label(event: Event & { currentTarget: HTMLInputElement }) {
    const input = event.currentTarget,
      chars = [...input.value];
    if (chars.length > session.limits.label_max)
      input.value = chars.slice(0, session.limits.label_max).join("");
    if (input.value) row.item.label = input.value;
    else delete row.item.label;
    session.changed();
  }
  const retry = $derived(canRetry(row));
  const hasTracks = $derived(row.tracks.length > 0);
  let filePicker = $state<HTMLInputElement>(),
    refused = $state<string[]>([]),
    addingTrack = $state(false),
    fromService = $state(false);
  // addPicked adds a title picked from a connected service as tracks of this chapter.
  // It goes in whole or not at all, and answers which. A chapter's own file or stream
  // becomes its first track when tracks are added, so it counts. A title that may be copied
  // can be copied in as this chapter's tracks instead.
  function addPicked(streams: PickedStream[]): boolean {
    if (
      streams.length === 0 ||
      !session.canAddTracks(row) ||
      trackCount(row) + streams.length > session.limits.tracks
    )
      return false;
    for (const stream of streams) session.addTrackStream(row.key, stream);
    return true;
  }
  async function addFiles(event: Event & { currentTarget: HTMLInputElement }) {
    const files = [...(event.currentTarget.files ?? [])];
    event.currentTarget.value = "";
    refused = await session.addTrackFiles(row.key, files);
  }
</script>

<div class="body">
  <div class="line">
    <label class="label" for={id + "-label"}>{m.builder_label()}</label>
    <input
      id={id + "-label"}
      class="label-input"
      type="text"
      value={row.item.label ?? ""}
      oninput={label}
      placeholder={String(n)}
      autocomplete="off"
      aria-describedby={id + "-label-help"}
    />
    <span class="tools">
      <Button
        iconOnly
        icon="up"
        variant="quiet"
        label={m.builder_item_up()}
        disabled={index === 0}
        onclick={() => session.move(index, -1)}
      />
      <Button
        iconOnly
        icon="chevron"
        variant="quiet"
        label={m.builder_item_down()}
        disabled={last}
        onclick={() => session.move(index, 1)}
      />
      <Button
        iconOnly
        icon="close"
        variant="quiet"
        label={m.builder_item_remove()}
        onclick={() => session.remove(row.key)}
      />
    </span>
  </div>
  <p id={id + "-label-help"} class="hint">
    {m.builder_label_help({ max: session.limits.label_max })}
  </p>
  {#if row.item.icon && row.item.web_icon}<p class="status">{m.icon_both_note()}</p>{/if}
  {#if row.item.stream && !hasTracks}
    <BuilderStream {session} {row} />
  {:else if status}
    <p class="status" class:failed={row.failure !== ""}>
      {#if row.progress !== null}<progress max="1" value={row.progress} aria-hidden="true"
        ></progress>{/if}
      <span>{status}</span>
      {#if retry}<Button
          variant="quiet"
          icon="refresh"
          label={m.builder_retry()}
          onclick={() => session.retry(row.key)}
        />
      {:else if row.failure}<span class="hint">{m.builder_item_readd()}</span>{/if}
    </p>
  {/if}
  <BuilderListen {row} />
  {#if fromFile(row.item.copy)}<BuilderMadeFrom copy={row.item.copy} />{/if}
  <BuilderCutOffer {session} {row} />
  {#if hasTracks}
    <ol class="tracks" aria-label={m.builder_tracks_heading({ n })}>
      {#each row.tracks as track, t (track.key)}
        <BuilderTrackRow
          {session}
          row={track}
          chapter={n}
          index={t}
          last={t === row.tracks.length - 1}
        />
      {/each}
    </ol>
  {/if}
  <div class="add-tracks">
    {#if addingTrack}
      <Button
        variant="quiet"
        icon="music"
        label={m.builder_track_add_files()}
        onclick={() => {
          addingTrack = false;
          filePicker?.click();
        }}
      />
      <Button
        variant="quiet"
        icon="stream"
        label={m.builder_track_add_stream()}
        onclick={() => {
          addingTrack = false;
          session.addTrackStream(row.key);
        }}
      />
      <Button
        variant="quiet"
        icon="link"
        label={m.builder_add_service()}
        onclick={() => {
          addingTrack = false;
          fromService = true;
        }}
      />
      <Button
        variant="quiet"
        icon="close"
        iconOnly
        label={m.builder_cancel()}
        onclick={() => (addingTrack = false)}
      />
    {:else}
      <Button
        variant="quiet"
        icon="plus"
        label={m.builder_track_add()}
        disabled={!session.canAddTracks(row)}
        onclick={() => (addingTrack = true)}
      />
    {/if}
    <input
      bind:this={filePicker}
      type="file"
      accept="audio/*,.zip"
      multiple
      hidden
      onchange={addFiles}
    />
  </div>
  {#if fromService}<ServicePicker
      titleMax={session.limits.title_max}
      onpick={addPicked}
      ontitle={(item) => session.details.added(item)}
      onclose={() => (fromService = false)}
      copy={{
        limits: session.limits,
        loudnorm: session.loudnorm,
        oncopy: (title: CopiedTitle) => session.addCopied(title, row.key),
        into: true,
      }}
    />{/if}
  {#if refused.length}<p class="status failed">
      {m.builder_refused({
        mb: Math.floor(session.limits.upload_bytes / (1 << 20)),
        names: refused.join(", "),
      })}
    </p>{/if}
</div>

<style>
  .body {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: 0.5rem;
  }
  .line {
    display: flex;
    align-items: center;
    gap: 0.5rem;
  }
  .label {
    font-size: 0.9rem;
    font-weight: 600;
  }
  .label-input {
    width: 4.5rem;
    min-height: var(--hit-target);
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
    background: var(--bg-surface);
    color: var(--text-primary);
    padding: 0.4rem 0.25rem;
    font-size: 1rem;
    font-weight: 700;
    text-align: center;
  }
  .tools {
    display: flex;
    margin-left: auto;
  }
  .status {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.5rem;
    color: var(--text-secondary);
    font-size: 0.85rem;
  }
  .status.failed {
    color: var(--status-error);
  }
  progress {
    width: 6rem;
    accent-color: var(--accent-kit);
  }
  .hint {
    color: var(--text-secondary);
    font-size: 0.85rem;
  }
  .tracks {
    display: grid;
    gap: 0.4rem;
    list-style: none;
    margin: 0;
    padding: 0 0 0 0.75rem;
    border-left: 2px solid var(--border-subtle);
  }
  .add-tracks {
    display: flex;
    flex-wrap: wrap;
    gap: 0.25rem;
  }
</style>
