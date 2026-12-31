<script lang="ts">
  // A series mark on a cover: a number in a corner, a ribbon or a spine. A series name
  // marked before brings its look back, so the next book only needs its number.
  import { onMount } from "svelte";
  import type { BuilderCoverSeries } from "../api/types.gen";
  import type { CoverEditorState } from "../cover-editor.svelte";
  import { cornerLabel, fontLabel, markLabel } from "../cover-labels";
  import { getSeries, type CoverWork } from "../cover-store";
  import {
    CORNERS,
    FONTS,
    MARK_KINDS,
    MAX_NUMBER,
    MAX_SERIES,
    lookFor,
    type CoverMark,
  } from "../cover-words";
  import { BACKING, coloursOf } from "../cover-draw";
  import { m } from "../paraglide/messages.js";
  import Button from "./Button.svelte";
  import CoverColours from "./CoverColours.svelte";

  let { editor, work }: { editor: CoverEditorState; work: CoverWork } = $props();
  const id = $props.id();
  let looks = $state.raw<readonly BuilderCoverSeries[]>([]),
    remembered = $state(false);
  const mark = $derived(work.mark),
    colours = $derived(coloursOf(work.layers));
  const fresh = $derived<CoverMark>({
    kind: "corner",
    at: "top-right",
    name: "",
    number: "",
    colour: colours[0] ?? BACKING,
    font: "round",
  });
  // The places that differ for this kind of mark: a ribbon is up or down, a spine left or right.
  const places = $derived(
    mark?.kind === "ribbon"
      ? CORNERS.filter((at) => at.endsWith("right"))
      : mark?.kind === "spine"
        ? CORNERS.filter((at) => at.startsWith("top"))
        : CORNERS,
  );
  const here = $derived(
    places.find(
      (at) =>
        at === mark?.at ||
        (mark?.kind === "ribbon"
          ? at.split("-")[0] === mark.at.split("-")[0]
          : mark?.kind === "spine" && at.split("-")[1] === mark.at.split("-")[1]),
    ),
  );

  // Looks that cannot be read only mean the parent chooses one.
  onMount(() => {
    getSeries().then(
      (list) => {
        looks = list;
      },
      () => undefined,
    );
  });

  function change(part: Partial<CoverMark>, run = "") {
    if (run) editor.once(run);
    else editor.step();
    editor.putMark({ ...(mark ?? fresh), ...part });
  }
  function named(name: string) {
    const look = lookFor(name, looks);
    remembered = look !== undefined;
    change({ ...look, name }, "series");
  }
</script>

<section aria-label={m.cover_editor_series()}>
  <div class="pair">
    <label class="field">
      {m.cover_editor_series_name()}
      <input
        type="text"
        maxlength={MAX_SERIES}
        autocomplete="off"
        list={id + "-names"}
        value={mark?.name ?? ""}
        oninput={(e) => named(e.currentTarget.value)}
        onchange={() => editor.settle()}
      />
    </label>
    <label class="field">
      {m.cover_editor_series_number()}
      <input
        type="text"
        inputmode="decimal"
        maxlength={MAX_NUMBER}
        autocomplete="off"
        value={mark?.number ?? ""}
        oninput={(e) => change({ number: e.currentTarget.value }, "number")}
        onchange={() => editor.settle()}
      />
    </label>
  </div>
  <datalist id={id + "-names"}>
    {#each looks as look (look.name)}<option value={look.name}></option>{/each}
  </datalist>
  <p class="hint" role="status">
    {remembered ? m.cover_editor_series_back() : m.cover_editor_series_help()}
  </p>
  <div class="row" role="group" aria-label={m.cover_editor_series_style()}>
    <Button
      label={m.cover_editor_series_none()}
      pressed={!mark}
      onclick={() => {
        if (mark) {
          editor.step();
          editor.putMark(undefined);
          remembered = false;
        }
      }}
    />
    {#each MARK_KINDS as kind (kind)}<Button
        label={markLabel(kind)}
        pressed={mark?.kind === kind}
        onclick={() => change({ kind })}
      />{/each}
  </div>
  {#if mark}
    {#if mark.kind === "corner" && !mark.number.trim()}<p class="hint">
        {m.cover_editor_series_needs_number()}
      </p>{/if}
    <div class="row" role="group" aria-label={m.cover_editor_series_where()}>
      {#each places as at (at)}<Button
          label={cornerLabel(at, mark.kind)}
          pressed={here === at}
          onclick={() => change({ at })}
        />{/each}
    </div>
    <label class="field">
      {m.cover_editor_letters()}
      <select
        value={mark.font}
        onchange={(e) => {
          const font = FONTS.find((f) => f === e.currentTarget.value);
          if (font) change({ font });
        }}
      >
        {#each FONTS as font (font)}<option value={font}>{fontLabel(font)}</option>{/each}
      </select>
    </label>
    <CoverColours
      {colours}
      label={m.cover_editor_series_colour()}
      value={mark.colour}
      onchoose={(colour) => change({ colour })}
    />
  {/if}
</section>

<style>
  section {
    display: grid;
    gap: 0.7rem;
  }
  .row {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.5rem;
  }
  .pair {
    display: grid;
    grid-template-columns: 2fr 1fr;
    gap: 0.75rem;
  }
  .field {
    display: grid;
    gap: 0.2rem;
    min-width: 0;
    font-size: 0.9rem;
  }
  input,
  select {
    width: 100%;
    min-height: var(--hit-target);
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
    background: var(--bg-surface);
    color: var(--text-primary);
    padding: 0.45rem 0.65rem;
    font-size: 1rem;
  }
  .hint {
    color: var(--text-secondary);
    font-size: 0.85rem;
  }
</style>
