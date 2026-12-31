<script lang="ts">
  // One library card opened: its cover, how full it is against the published limits,
  // and its chapters in card order with their icons and labels. Each track can be
  // heard on this device and, when adding, put into the draft; tracks a search names stand out.
  import type { BuilderLibraryCard, BuilderLibraryTrack, BuilderLimits } from "../api/types.gen";
  import { m } from "../paraglide/messages.js";
  import { duration } from "../builder";
  import { fullness, matchingTracks, trackTitle, usable } from "../builder-library";
  import Button from "./Button.svelte";
  import Icon from "./Icon.svelte";
  import PixelIcon from "./PixelIcon.svelte";

  let {
    card,
    query,
    limits,
    mode,
    playing,
    onlisten,
    onadd,
    onaddall,
    onchoose,
  }: {
    card: BuilderLibraryCard;
    query: string;
    limits: BuilderLimits;
    mode: "add" | "choose";
    playing: number;
    onlisten: (track: BuilderLibraryTrack, index: number) => void;
    onadd: (track: BuilderLibraryTrack) => void;
    onaddall: () => void;
    onchoose: () => void;
  } = $props();
  const full = $derived(fullness(card, limits));
  const matches = $derived(matchingTracks(card, query));
  const addable = $derived(card.tracks.filter(usable).length);
  // The first track of each chapter heads it; later tracks of the same chapter sit under it.
  const firsts = $derived(
    new Set(
      card.tracks.map((t, i) => (i === 0 || card.tracks[i - 1]?.chapter !== t.chapter ? i : -1)),
    ),
  );
</script>

<div class="head">
  {#if card.cover_url}<img class="cover" src={card.cover_url} alt="" />{:else}<span
      class="cover blank"
      aria-hidden="true"
    >
      <Icon name="music" />
    </span>{/if}
  <div class="about">
    <h4>{card.title}</h4>
    <p class="hint">
      {m.builder_library_fullness({
        tracks: full.tracks,
        tracksMax: full.tracksMax,
        duration: duration(full.seconds),
        durationMax: duration(full.secondsMax),
        mb: full.mb,
        mbMax: full.mbMax,
      })}
    </p>
    {#if matches.size}<p class="hint">{m.builder_library_matches({ count: matches.size })}</p>{/if}
    <div class="actions">
      {#if mode === "add"}
        <Button
          variant="primary"
          icon="plus"
          label={m.builder_library_add_all({ count: addable })}
          disabled={addable === 0}
          onclick={onaddall}
        />
      {:else if card.editable}
        <Button variant="primary" label={m.builder_library_edit()} onclick={onchoose} />
      {:else}
        <p class="note">{card.archived ? m.card_history_removed() : m.builder_library_podcast()}</p>
      {/if}
    </div>
  </div>
</div>

<ol class="tracks">
  {#each card.tracks as track, i (track.chapter_key + "/" + track.track_key + "/" + i)}
    <li class:match={matches.has(i)} class:sub={!firsts.has(i)}>
      <span class="icon">
        {#if track.icon_url}<PixelIcon src={track.icon_url} size={28} />{/if}
      </span>
      <span class="label" aria-hidden={!firsts.has(i)}>
        {firsts.has(i) ? track.label || track.chapter + 1 : ""}
      </span>
      <span class="text">
        <span class="title">
          {trackTitle(track) || m.builder_item_untitled({ n: track.chapter + 1 })}
        </span>
        {#if firsts.has(i) && track.chapter_title && track.title && track.chapter_title !== track.title}<span
            class="hint"
          >
            {track.chapter_title}
          </span>{/if}
        <span class="hint">
          {#if track.audio}{duration(
              track.audio.duration,
            )}{:else if track.stream_url}{m.builder_stream_badge()}{:else}{m.builder_library_unusable()}{/if}
        </span>
      </span>
      {#if track.audio}
        <Button
          iconOnly
          variant="quiet"
          icon={playing === i ? "stop" : "play"}
          pressed={playing === i}
          label={playing === i
            ? m.builder_library_stop()
            : m.builder_library_listen({ title: trackTitle(track) })}
          onclick={() => onlisten(track, i)}
        />
      {/if}
      {#if mode === "add" && usable(track)}
        <Button
          iconOnly
          variant="quiet"
          icon="plus"
          label={m.builder_reuse_add({ title: trackTitle(track) })}
          onclick={() => onadd(track)}
        />
      {/if}
    </li>
  {/each}
</ol>

<style>
  .head {
    display: flex;
    gap: 0.9rem;
    align-items: flex-start;
  }
  .cover {
    width: 6rem;
    flex: 0 0 6rem;
    border-radius: var(--radius-md);
    object-fit: cover;
    aspect-ratio: 1;
  }
  .blank {
    display: grid;
    place-items: center;
    background: var(--bg-surface-raised);
    color: var(--text-secondary);
  }
  .about {
    display: grid;
    gap: 0.3rem;
    min-width: 0;
  }
  h4 {
    font-family: var(--font-heading);
    font-size: 1.1rem;
    font-weight: 700;
    overflow-wrap: anywhere;
  }
  .hint {
    color: var(--text-secondary);
    font-size: 0.85rem;
  }
  .note {
    color: var(--text-secondary);
    font-size: 0.85rem;
  }
  .actions {
    display: flex;
    flex-wrap: wrap;
    gap: 0.5rem;
    margin-block-start: 0.3rem;
  }
  .tracks {
    display: grid;
    gap: 0.15rem;
    list-style: none;
    margin: 0.75rem 0 0;
    padding: 0;
  }
  li {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    padding: 0.3rem 0.4rem;
    border-radius: var(--radius-sm);
  }
  li.sub {
    padding-inline-start: 2.4rem;
  }
  li.match {
    background: var(--bg-surface-raised);
    outline: 1px solid var(--accent-kit);
  }
  .icon {
    flex: 0 0 28px;
    display: grid;
    place-items: center;
  }
  .sub .icon {
    display: none;
  }
  .label {
    flex: 0 0 2.2rem;
    text-align: center;
    font-weight: 700;
    color: var(--text-secondary);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .text {
    display: grid;
    flex: 1;
    min-width: 0;
  }
  .title {
    overflow-wrap: anywhere;
  }
</style>
