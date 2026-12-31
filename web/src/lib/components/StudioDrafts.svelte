<script lang="ts">
  // The drafts on Studio's first page: each with its cover, what it is, and one
  // line saying how its audio stands, so a parent sees what is ready without opening it.
  import type { BuilderDraftSummary } from "../api/types.gen";
  import { draftStatus } from "../builder-drafts";
  import { m } from "../paraglide/messages.js";
  import Button from "./Button.svelte";
  import Icon from "./Icon.svelte";

  let {
    drafts,
    opening,
    onopen,
  }: { drafts: readonly BuilderDraftSummary[]; opening: number; onopen: (id: number) => void } =
    $props();

  // meta counts chapters and the cards already made, in the singular for one and leaving out none.
  function meta(items: number, cards: number): string {
    const parts = [
      items === 1 ? m.builder_draft_chapter_one() : m.builder_draft_chapters({ count: items }),
    ];
    if (cards > 0)
      parts.push(
        cards === 1
          ? m.builder_draft_card_made_one()
          : m.builder_draft_cards_made({ count: cards }),
      );
    return parts.join(" · ");
  }
  const when = (ms: number) =>
    new Date(ms).toLocaleString(undefined, { dateStyle: "medium", timeStyle: "short" });
</script>

<h3 class="sub">{m.builder_drafts_heading()}</h3>
{#if drafts.length === 0}<p class="hint">{m.builder_drafts_empty()}</p>{/if}
<ul class="drafts">
  {#each drafts as draft (draft.id)}
    {@const status = draftStatus(draft)}
    <li>
      <span class="cover" aria-hidden="true">
        {#if draft.cover_image}<img src={draft.cover_image} alt="" loading="lazy" />
        {:else}<Icon name="studio" />{/if}
      </span>
      <div class="summary">
        <span class="badge">
          {draft.editing ? m.builder_draft_editing() : m.builder_draft_new()}
        </span>
        <strong>{draft.title || m.builder_draft_untitled()}</strong>
        <span class="status {status.tone}">{status.text}</span>
        <span class="meta">{meta(draft.items, draft.cards)} · {when(draft.updated_at)}</span>
      </div>
      <Button
        label={m.builder_open()}
        pending={opening === draft.id}
        disabled={opening !== 0}
        onclick={() => onopen(draft.id)}
      />
    </li>
  {/each}
</ul>

<style>
  .hint {
    color: var(--text-secondary);
  }
  .sub {
    font-family: var(--font-heading);
    font-size: 1.2rem;
    font-weight: 700;
  }
  .drafts {
    display: grid;
    gap: 0.75rem;
    list-style: none;
    padding: 0;
    margin: 0;
  }
  .drafts > li {
    display: grid;
    grid-template-columns: 3.5rem minmax(0, 1fr) auto;
    align-items: center;
    gap: 0.75rem;
    padding: 0.75rem 1rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-lg);
    background: var(--bg-surface);
  }
  /* A card's cover is taller than it is wide: the same shape here, so nothing is cut off. */
  .cover {
    display: grid;
    place-items: center;
    width: 3.5rem;
    aspect-ratio: 250 / 396;
    overflow: hidden;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
    background: var(--bg-surface-raised);
    color: var(--text-secondary);
  }
  .cover img {
    width: 100%;
    height: 100%;
    object-fit: cover;
  }
  .summary {
    display: grid;
    gap: 0.2rem;
    min-width: 0;
  }
  .badge {
    justify-self: start;
    padding: 0.05rem 0.5rem;
    border: 1px solid var(--border-subtle);
    border-radius: 999px;
    color: var(--text-secondary);
    font-size: 0.75rem;
  }
  strong {
    font-family: var(--font-heading);
    font-size: 1.05rem;
    overflow-wrap: anywhere;
  }
  .status,
  .meta {
    color: var(--text-secondary);
    font-size: 0.85rem;
  }
  .status.ok {
    color: var(--status-ok);
    font-weight: 600;
  }
  .status.error {
    color: var(--status-error);
    font-weight: 600;
  }
  .status.busy {
    color: var(--text-primary);
  }
</style>
