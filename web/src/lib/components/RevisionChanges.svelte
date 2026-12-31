<script lang="ts">
  import type { Change } from "../card-history";
  import { categoryName, displayPath, changedText } from "../card-history";
  import { m } from "../paraglide/messages.js";
  import RevisionValue from "./RevisionValue.svelte";
  let {
    changes,
    images,
    selected = [],
    preview = false,
    ontoggle,
  }: {
    changes: Change[];
    images: Record<string, string>;
    selected?: number[];
    preview?: boolean;
    ontoggle?: ((id: number) => void) | undefined;
  } = $props();
  const kinds: Record<string, () => string> = {
    move: m.card_history_move,
    add: m.card_history_add,
    remove: m.card_history_remove,
    field: m.card_history_field,
  };
</script>

{#if !changes.length}<p>{m.card_history_no_changes()}</p>{/if}
<ul>
  {#each changes as ch (ch.id)}
    {@const text = ["title", "description", "chapter_names", "track_names", "labels"].includes(
      ch.category,
    )
      ? changedText(preview ? ch.current : ch.before, ch.after)
      : null}
    <li>
      <div class="head">
        {#if ontoggle}<input
            aria-label={m.card_history_select({ path: displayPath(ch.path) })}
            type="checkbox"
            checked={selected.includes(ch.id)}
            onchange={() => ontoggle?.(ch.id)}
          />{/if}
        <strong>{categoryName(ch.category)}{ch.context ? " · " + ch.context : ""}</strong><small>
          {kinds[ch.kind]?.() ?? ch.kind}
        </small>
      </div>
      <small>{displayPath(ch.path)}</small>
      <div class="values">
        <div>
          <b>
            {preview ? m.card_history_live() : m.card_history_left()}
          </b>{#if text}{text.prefix}<mark>{text.left}</mark>{text.suffix}{:else}<RevisionValue
              value={preview ? ch.current : ch.before}
              {images}
            />{/if}
        </div>
        <div>
          <b>{m.card_history_right()}</b>{#if text}{text.prefix}<mark>
              {text.right}
            </mark>{text.suffix}{:else}<RevisionValue value={ch.after} {images} />{/if}
        </div>
      </div>
      {#if preview && ch.conflict}<p>{m.card_history_conflict()}</p>
        <RevisionValue value={ch.before} {images} />{/if}
      {#if ch.blocked}<p>{m.card_history_blocked()}</p>{/if}
      {#if ch.inherited}<small>{m.card_history_inherited({ count: ch.inherited })}</small>{/if}
    </li>
  {/each}
</ul>

<style>
  ul {
    list-style: none;
    padding: 0;
    margin: 0.5rem 0;
    display: grid;
    gap: 0.55rem;
  }
  li {
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
    padding: 0.6rem;
    overflow-wrap: anywhere;
  }
  .head {
    display: flex;
    gap: 0.45rem;
    align-items: center;
    flex-wrap: wrap;
  }
  mark {
    background-color: var(--bg-surface-raised);
    color: var(--text-primary);
    font-weight: 650;
    text-decoration: underline;
  }
  small,
  b {
    color: var(--text-secondary);
  }
  b {
    display: block;
    font-size: 0.8rem;
  }
  .values {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 0.65rem;
    margin-block-start: 0.45rem;
    white-space: pre-wrap;
  }
  @media (max-width: 480px) {
    .values {
      grid-template-columns: 1fr;
    }
  }
</style>
