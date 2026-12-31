<script lang="ts">
  // "On the card" for copying a connected title's audio: the whole book, a chapter for
  // each chapter, or chunks of about 10, 20 or 30 minutes. The server plans the pieces from
  // the title's originals for each choice; the sheet shows the size, the tracks and how many cards it takes, and
  // the loudness choice. Add starts the copy on the server; the page may close after.
  // Into one chapter (its Add a track), every piece is a track of that chapter, so the
  // choices name tracks and a title longer than one card is refused: a chapter is never
  // split across cards. A service that takes listening reports shows how they stand.
  import { onMount, untrack } from "svelte";
  import type {
    BuilderCopyPlan,
    BuilderCopyProgress,
    BuilderLimits,
    ServiceConnection,
    ServiceItem,
  } from "../api/types.gen";
  import { BuilderError, duration } from "../builder";
  import type { CopiedTitle } from "../builder-copies.svelte";
  import { failureLabel } from "../builder-labels";
  import { layOut, summarize } from "../copy-layout";
  import { CHUNK_MINUTES, getCopyPlan, whenPrepared, type CopyLayout } from "../copies";
  import { m } from "../paraglide/messages.js";
  import { mediaSize } from "../studio-media";
  import Button from "./Button.svelte";
  import ServiceCopyProgress from "./ServiceCopyProgress.svelte";
  import ServiceReportsLine from "./ServiceReportsLine.svelte";

  let {
    service,
    item,
    limits,
    loudnorm,
    pending,
    onadd,
    into = false,
    reports,
  }: {
    service: number;
    item: ServiceItem;
    limits: BuilderLimits;
    loudnorm: boolean;
    pending: boolean;
    onadd: (title: CopiedTitle) => void;
    into?: boolean;
    reports?: ServiceConnection | undefined;
  } = $props();
  const id = $props.id();
  let layout = $state<CopyLayout>("parts"),
    minutes = $state<number>(CHUNK_MINUTES[1]),
    even = $state(untrack(() => loudnorm));
  let plan = $state<BuilderCopyPlan | null>(null),
    planning = $state(false),
    preparing = $state(false), // the service is still getting the title's files
    progress = $state<BuilderCopyProgress | null>(null), // how far it is, when it says
    planError = $state("");
  let live = true,
    asked = 0;
  const laid = $derived(plan ? layOut(plan.pieces, layout, item.title, limits) : []);
  const chapters = $derived(
    into
      ? [{ title: item.title, tracks: laid.flatMap((chapter) => chapter.tracks) }].filter(
          (c) => c.tracks.length > 0,
        )
      : laid,
  );
  const summary = $derived(summarize(chapters, limits));
  const tooLong = $derived(into && summary.cards > 1);

  // load asks for the plan of the current choice, and goes on asking while the service gets
  // the title's files. A new choice, Back or closing the sheet stops it.
  async function load() {
    const mine = ++asked,
      want = layout,
      target = minutes * 60,
      wanted = () => mine === asked && live;
    plan = null;
    planError = "";
    planning = true;
    try {
      const next = await whenPrepared(
        () => getCopyPlan(service, item.id, want, target),
        wanted,
        (next) => {
          preparing = true;
          progress = next;
        },
      );
      if (next) plan = next;
    } catch (e) {
      if (wanted())
        planError = e instanceof BuilderError ? failureLabel(e.code) : m.copy_plan_failed();
    } finally {
      if (mine === asked) planning = preparing = false;
    }
  }

  function add() {
    if (!plan) return;
    onadd({ service, item: item.id, layout, target: minutes * 60, loudnorm: even, chapters });
  }

  // A new choice asks for its plan; minutes matter for chunks alone.
  $effect(() => {
    void layout;
    if (layout === "chunks") void minutes;
    untrack(() => void load());
  });
  onMount(() => () => {
    live = false;
  });
</script>

<fieldset disabled={pending}>
  <legend>{m.services_layout_title()}</legend>
  <label class="choice">
    <input type="radio" name={id + "-layout"} value="whole" bind:group={layout} />
    <span class="copy">
      <span>{m.copy_layout_whole()}</span><span class="meta">
        {into ? m.copy_layout_whole_tracks_help() : m.copy_layout_whole_help()}
      </span>
    </span>
  </label>
  <label class="choice">
    <input type="radio" name={id + "-layout"} value="parts" bind:group={layout} />
    <span class="copy">
      <span>{into ? m.copy_layout_parts_tracks() : m.copy_layout_parts()}</span><span class="meta">
        {into ? m.copy_layout_parts_tracks_help() : m.copy_layout_parts_help()}
      </span>
    </span>
  </label>
  <label class="choice">
    <input type="radio" name={id + "-layout"} value="chunks" bind:group={layout} />
    <span class="copy">
      <span>{m.copy_layout_chunks()}</span><span class="meta">{m.copy_layout_chunks_help()}</span>
    </span>
  </label>
  {#if layout === "chunks"}
    <div class="minutes" role="radiogroup" aria-label={m.copy_chunk_length()}>
      {#each CHUNK_MINUTES as n (n)}
        <label class="chip" class:on={minutes === n}>
          <input
            type="radio"
            name={id + "-minutes"}
            value={n}
            bind:group={minutes}
          />{m.copy_chunk_minutes({ minutes: n })}
        </label>
      {/each}
    </div>
  {/if}
</fieldset>

<div class="summary" aria-live="polite">
  {#if preparing}
    <p role="status">{m.copy_preparing()}</p>
    {#if progress}<ServiceCopyProgress {progress} />{/if}
    <p class="meta">{m.copy_preparing_help()}</p>
  {:else if planning}<p class="meta" role="status">{m.copy_planning()}</p>
  {:else if planError}<p class="error" role="alert">{planError}</p>
  {:else if plan}
    <dl>
      <div>
        <dt>{m.copy_size_label()}</dt>
        <dd>{m.copy_size_value({ size: mediaSize(summary.bytes) })}</dd>
      </div>
      <div>
        <dt>{m.copy_length_label()}</dt>
        <dd>{duration(summary.seconds)}</dd>
      </div>
      <div>
        <dt>{m.copy_tracks_label()}</dt>
        <dd>{summary.tracks}</dd>
      </div>
      {#if !into}<div>
          <dt>{m.copy_cards_label()}</dt>
          <dd>{summary.cards}</dd>
        </div>{/if}
    </dl>
    {#if tooLong}<p class="error" role="alert">{m.copy_too_long_for_chapter()}</p>{/if}
  {/if}
</div>

<label class="choice">
  <input type="checkbox" bind:checked={even} disabled={pending} />
  <span class="copy">
    <span>{m.copy_loudnorm()}</span><span class="meta">{m.builder_loudnorm_help()}</span>
  </span>
</label>
<p class="meta">{m.copy_note()}</p>
{#if reports}<ServiceReportsLine service={reports} />{/if}
<div>
  <Button
    variant="primary"
    icon="plus"
    label={m.copy_add()}
    {pending}
    disabled={!plan || chapters.length === 0 || tooLong}
    onclick={add}
  />
</div>

<style>
  fieldset {
    display: grid;
    gap: 0.15rem;
    min-width: 0;
    border: 0;
    padding: 0;
    margin: 0;
  }
  legend {
    padding: 0;
    font-family: var(--font-heading);
    font-size: 1.1rem;
    font-weight: 700;
  }
  .choice {
    display: flex;
    align-items: center;
    gap: 0.6rem;
    min-height: var(--hit-target);
    padding-block: 0.25rem;
  }
  .choice input {
    flex: none;
    width: 1.2rem;
    height: 1.2rem;
    accent-color: var(--accent-kit);
  }
  .copy {
    display: grid;
    gap: 0.1rem;
  }
  .meta {
    color: var(--text-secondary);
    font-size: 0.85rem;
  }
  .error {
    color: var(--status-error);
    font-size: 0.85rem;
  }
  .minutes {
    display: flex;
    flex-wrap: wrap;
    gap: 0.4rem;
    padding-inline-start: 1.8rem;
  }
  .chip {
    display: inline-flex;
    align-items: center;
    min-height: var(--hit-target);
    padding: 0 0.85rem;
    border: 1px solid var(--border-subtle);
    border-radius: 999px;
    cursor: pointer;
  }
  .chip.on {
    border-color: var(--accent-kit);
    font-weight: 600;
  }
  .chip input {
    position: absolute;
    opacity: 0;
    width: 1px;
    height: 1px;
  }
  .chip:focus-within {
    outline: 2px solid var(--accent-kit);
    outline-offset: 2px;
  }
  dl {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(6.5rem, 1fr));
    gap: 0.5rem;
    margin: 0;
  }
  dl div {
    display: grid;
    gap: 0.1rem;
    padding: 0.5rem 0.65rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
  }
  dt {
    color: var(--text-secondary);
    font-size: 0.8rem;
  }
  dd {
    margin: 0;
    font-weight: 700;
  }
</style>
