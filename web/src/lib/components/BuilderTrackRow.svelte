<script lang="ts">
  // One track of a chapter with several: its title, an icon of its own (else the
  // chapter's shows), its file or stream and where its audio stands, and order and removal.
  import { m } from "../paraglide/messages.js";
  import type { BuilderSession, Row } from "../builder-session.svelte";
  import { canRetry, rowStatus } from "../builder-row-status";
  import { numeralOf } from "../builder-tidy";
  import Button from "./Button.svelte";
  import BuilderListen from "./BuilderListen.svelte";
  import BuilderStream from "./BuilderStream.svelte";
  import Icon from "./Icon.svelte";
  import IconPicker from "./IconPicker.svelte";
  import PixelIcon from "./PixelIcon.svelte";

  let {
    session,
    row,
    chapter,
    index,
    last,
  }: { session: BuilderSession; row: Row; chapter: number; index: number; last: boolean } =
    $props();
  const t = $derived(index + 1);
  const iconURL = $derived(session.iconImage(row.item.icon));
  // A track with no icon shows its chapter's, or the chapter's numeral, faded.
  const fallback = $derived.by(() => {
    const ch = session.chapterOf(row.key);
    return (
      session.iconImage(ch?.item.icon) ||
      (ch?.item.web_icon ? "" : numeralOf(session, chapter - 1, ch?.item.label).url)
    );
  });
  const status = $derived(rowStatus(row));
  const flagged = $derived(
    (session.view?.problems ?? []).some((p) => p.item === chapter && p.track === t),
  );
  let picking = $state(false);
</script>

<li class:flagged>
  <div class="head">
    <button
      type="button"
      class="icon"
      aria-label={m.icon_picker_track_open({ n: chapter, track: t })}
      title={m.icon_picker_track_open({ n: chapter, track: t })}
      onclick={() => (picking = true)}
    >
      {#if iconURL}<PixelIcon src={iconURL} size={24} />
      {:else if fallback}<span class="inherited" title={m.builder_track_icon_inherited()}>
          <PixelIcon src={fallback} size={24} />
        </span>
      {:else}<Icon name="plus" />{/if}
    </button>
    <label class="title">
      <span class="sr-only">{m.builder_track_title({ n: chapter, track: t })}</span>
      <input
        type="text"
        bind:value={row.item.title}
        oninput={() => session.changed()}
        placeholder={m.builder_track_untitled({ track: t })}
        maxlength={session.limits.title_max}
        autocomplete="off"
      />
    </label>
    <span class="tools">
      <Button
        iconOnly
        icon="up"
        variant="quiet"
        label={m.builder_track_up()}
        disabled={index === 0}
        onclick={() => session.moveTrack(row.key, -1)}
      />
      <Button
        iconOnly
        icon="chevron"
        variant="quiet"
        label={m.builder_track_down()}
        disabled={last}
        onclick={() => session.moveTrack(row.key, 1)}
      />
      <Button
        iconOnly
        icon="close"
        variant="quiet"
        label={m.builder_track_remove()}
        onclick={() => session.removeTrack(row.key)}
      />
    </span>
  </div>
  {#if picking}<IconPicker
      {session}
      {row}
      n={chapter}
      track={t}
      onclose={() => (picking = false)}
    />{/if}
  {#if row.item.stream}
    <BuilderStream {session} {row} />
  {:else if status}
    <p class="status" class:failed={row.failure !== ""}>
      {#if row.progress !== null}<progress max="1" value={row.progress} aria-hidden="true"
        ></progress>{/if}
      <span>{status}</span>
      {#if canRetry(row)}<Button
          variant="quiet"
          icon="refresh"
          label={m.builder_retry()}
          onclick={() => session.retry(row.key)}
        />
      {:else if row.failure}<span class="hint">{m.builder_item_readd()}</span>{/if}
    </p>
  {/if}
  <BuilderListen {row} />
</li>

<style>
  li {
    container: track / inline-size;
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: 0.4rem;
    padding: 0.4rem 0.5rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
    background: var(--bg-surface);
  }
  li.flagged {
    border-color: var(--status-error);
  }
  .head {
    display: grid;
    grid-template-columns: var(--hit-target) minmax(0, 1fr) auto;
    grid-template-areas: "icon title tools";
    align-items: center;
    gap: 0.4rem;
  }
  .icon {
    grid-area: icon;
  }
  .title {
    grid-area: title;
  }
  .tools {
    grid-area: tools;
    justify-self: end;
  }
  /* On a phone the title gets the line; order and removal go under it. */
  @container track (max-width: 26rem) {
    .head {
      grid-template-columns: var(--hit-target) minmax(0, 1fr);
      grid-template-areas: "icon title" "tools tools";
      row-gap: 0.2rem;
    }
  }
  .icon {
    display: grid;
    place-items: center;
    width: var(--hit-target);
    height: var(--hit-target);
    border: 1px dashed var(--border-subtle);
    border-radius: var(--radius-md);
    color: var(--text-secondary);
  }
  .title {
    display: flex;
    min-width: 0;
  }
  input {
    min-height: var(--hit-target);
    width: 100%;
    min-width: 0;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
    background: var(--bg-surface);
    color: var(--text-primary);
    padding: 0.4rem 0.6rem;
    font-size: 1rem;
  }
  .tools {
    display: flex;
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
  }
  .inherited {
    display: grid;
    opacity: 0.55;
  }
  .sr-only {
    position: absolute;
    width: 1px;
    height: 1px;
    overflow: hidden;
    clip-path: inset(50%);
    white-space: nowrap;
  }
</style>
