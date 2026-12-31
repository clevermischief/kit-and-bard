<script lang="ts">
  import type { CardDetail } from "../api/types.gen";
  import { cardRuntime } from "../card-detail";
  import { m } from "../paraglide/messages.js";
  import { webIconPath } from "../streams";
  import ControlButton from "./ControlButton.svelte";
  import PixelIcon from "./PixelIcon.svelte";
  import StreamTrack from "./StreamTrack.svelte";
  let {
    detail,
    disabled,
    onplay,
  }: { detail: CardDetail; disabled: boolean; onplay: (chapter: string, track: string) => void } =
    $props();
  let limit = $state(50);
  // A web icon wins over a pixel icon on the same item.
  const iconFor = (item: { icon_url: string; web_icon?: boolean }, chapter: string, track = "") =>
    item.web_icon ? webIconPath(detail.card.id, chapter, track) : item.icon_url;
</script>

<section aria-labelledby="card-chapters-heading">
  <h3 id="card-chapters-heading">{m.card_chapters()}</h3>
  {#if !detail.contents_available}<p>
      {m.card_contents_unavailable()}
    </p>{:else if detail.chapters.length === 0}<p>{m.card_no_chapters()}</p>{/if}
  <ol class="chapters">
    {#each detail.chapters.slice(0, limit) as chapter, index (index)}
      <li>
        <div class="chapter-row">
          <!-- What the player draws for the chapter, not its place in the list. -->
          <span class="number" class:empty={!chapter.label}>{chapter.label}</span>
          {#if iconFor(chapter, chapter.key)}<PixelIcon src={iconFor(chapter, chapter.key)} />{/if}
          <span class="title">
            {chapter.title || m.card_chapter_number({ number: String(index + 1) })}
          </span>
          <span class="runtime">
            {chapter.tracks.length === 1 && chapter.tracks[0]?.type === "stream"
              ? m.stream_track()
              : cardRuntime(chapter.duration)}
          </span>
          <ControlButton
            label={m.card_play_chapter({ number: String(index + 1) })}
            icon="play"
            disabled={disabled || !chapter.key || !chapter.tracks[0]?.key}
            onactivate={() => onplay(chapter.key, chapter.tracks[0]?.key ?? "")}
          />
        </div>
        {#if chapter.tracks.length === 1 && chapter.tracks[0]?.type === "stream" && chapter.key}<StreamTrack
            cardID={detail.card.id}
            chapterKey={chapter.key}
            trackKey={chapter.tracks[0].key}
          />{/if}
        {#if chapter.tracks.length > 1}
          <ol class="tracks">
            {#each chapter.tracks as track, trackIndex (trackIndex)}
              <li>
                <div class="track-row">
                  {#if track.label && track.label !== chapter.label}<span class="number">
                      {track.label}
                    </span>{/if}
                  {#if iconFor(track, chapter.key, track.key)}<PixelIcon
                      src={iconFor(track, chapter.key, track.key)}
                      size={28}
                    />{/if}
                  <span class="title">
                    {track.title || m.card_track_number({ number: String(trackIndex + 1) })}
                  </span>
                  <span class="runtime">
                    {track.type === "stream" ? m.stream_track() : cardRuntime(track.duration)}
                  </span>
                  <ControlButton
                    label={m.card_play_track({
                      chapter: String(index + 1),
                      track: String(trackIndex + 1),
                    })}
                    icon="play"
                    disabled={disabled || !chapter.key || !track.key}
                    onactivate={() => onplay(chapter.key, track.key)}
                  />
                </div>
                {#if track.type === "stream" && chapter.key && track.key}<StreamTrack
                    cardID={detail.card.id}
                    chapterKey={chapter.key}
                    trackKey={track.key}
                  />{/if}
              </li>
            {/each}
          </ol>
        {/if}
      </li>
    {/each}
  </ol>
  {#if limit < detail.chapters.length}<button class="more" onclick={() => (limit += 50)}>
      {m.card_more_chapters()}
    </button>{/if}
</section>

<style>
  h3 {
    font-size: 1.1rem;
    font-weight: 650;
    margin-block: 1.2rem 0.6rem;
  }
  .chapters > li {
    border-top: 1px solid var(--border-subtle);
    padding-block: 0.6rem;
  }
  .chapter-row,
  .track-row {
    display: flex;
    align-items: center;
    gap: 0.6rem;
    min-width: 0;
  }
  .chapter-row {
    font-weight: 600;
  }
  /* The label as the player screen shows it: light text on a small dark tile. */
  .number {
    flex: none;
    display: grid;
    place-items: center;
    min-width: 1.75rem;
    height: 1.75rem;
    padding-inline: 0.3rem;
    border-radius: 0.35rem;
    background: var(--icon-screen);
    color: var(--player-dial);
    font-family: var(--font-heading);
    font-size: var(--font-size-min);
    font-weight: 750;
  }
  .number.empty {
    background: transparent;
  }
  .title {
    flex: 1;
    overflow-wrap: anywhere;
    min-width: 0;
    font-size: 0.9rem;
  }
  .runtime {
    color: var(--text-secondary);
    font-size: 0.75rem;
    font-weight: 400;
    white-space: nowrap;
  }
  .tracks {
    margin-inline-start: 1.7rem;
  }
  .track-row {
    padding-block: 0.3rem;
  }
  .more {
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-sm);
    padding: 0.5rem;
  }
  @media (max-width: 400px) {
    .chapter-row,
    .track-row {
      gap: 0.35rem;
    }
    .tracks {
      margin-inline-start: 0.6rem;
    }
  }
</style>
