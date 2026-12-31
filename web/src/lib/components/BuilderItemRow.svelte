<script lang="ts">
  // One chapter of a draft, as one line: a handle to drag it into place, its icon,
  // its title and where its audio stands. Tapping the title opens the chapter: the title
  // can be typed, and the rest of its controls are shown under it (BuilderItemBody).
  import { tick } from "svelte";
  import { m } from "../paraglide/messages.js";
  import type { BuilderSession, Row } from "../builder-session.svelte";
  import { rowSummary } from "../builder-row-status";
  import { numeralOf } from "../builder-tidy";
  import type { RowDrag } from "../drag-order.svelte";
  import Button from "./Button.svelte";
  import BuilderItemBody from "./BuilderItemBody.svelte";
  import Icon from "./Icon.svelte";
  import IconPicker from "./IconPicker.svelte";
  import PixelIcon from "./PixelIcon.svelte";

  let {
    session,
    row,
    index,
    last,
    open,
    ontoggle,
    drag,
  }: {
    session: BuilderSession;
    row: Row;
    index: number;
    last: boolean;
    open: boolean;
    ontoggle: (open: boolean) => void;
    drag: RowDrag;
  } = $props();
  const n = $derived(index + 1);
  const iconURL = $derived(session.iconImage(row.item.icon));
  // Shown, faded, until an icon is picked: the picture of the chapter's number, which
  // follows its label, or the label itself as the player will draw it.
  const numeral = $derived(numeralOf(session, index, row.item.label));
  const webPreview = $derived(row.item.web_icon ? (row.webCheck?.preview ?? "") : "");
  const flagged = $derived((session.view?.problems ?? []).some((p) => p.item === n));
  const summary = $derived(rowSummary(row));
  const shift = $derived(drag.shift(index));
  let picking = $state(false);
  let grip = $state<HTMLButtonElement>(),
    title = $state<HTMLInputElement>();

  // Opening a chapter from its title puts the cursor in the title, ready to type.
  async function openTitle() {
    ontoggle(true);
    await tick();
    title?.focus();
  }

  // The arrow keys move the chapter one place, for a keyboard and a screen reader.
  async function keys(event: KeyboardEvent) {
    const by = event.key === "ArrowUp" ? -1 : event.key === "ArrowDown" ? 1 : 0;
    if (by === 0 || (by < 0 && index === 0) || (by > 0 && last)) return;
    event.preventDefault();
    session.move(index, by);
    await tick();
    grip?.focus();
  }
</script>

<li
  class:flagged
  class:dragging={drag.from === index}
  class:sliding={drag.from >= 0 && drag.from !== index}
  style:transform={shift ? `translateY(${shift}px)` : undefined}
>
  <div class="head">
    <button
      bind:this={grip}
      type="button"
      class="grip"
      aria-label={m.builder_item_drag({ n })}
      title={m.builder_item_drag({ n })}
      onpointerdown={(e) => drag.start(e, index)}
      onpointermove={(e) => drag.moved(e)}
      onpointerup={(e) => drag.end(e, true)}
      onpointercancel={(e) => drag.end(e, false)}
      onkeydown={keys}
    >
      <Icon name="grip" />
    </button>
    <button
      type="button"
      class="icon"
      aria-label={m.icon_picker_open({ n })}
      title={m.icon_picker_open({ n })}
      onclick={() => (picking = true)}
    >
      {#if iconURL}<PixelIcon src={iconURL} size={28} />
      {:else if !row.item.web_icon && numeral.url}<span
          class="numeral"
          title={m.builder_icon_default({ n: numeral.number })}
        >
          <PixelIcon src={numeral.url} size={28} />
        </span>
      {:else if !row.item.web_icon && numeral.drawn}<span class="numeral drawn">
          {numeral.drawn}
        </span>
      {:else if !row.item.web_icon}<Icon name="plus" />{/if}
      {#if row.item.web_icon}
        <span class="web" class:alone={!iconURL}>
          {#if webPreview}<PixelIcon src={webPreview} size={iconURL ? 16 : 28} />{:else}<Icon
              name="stream"
            />{/if}
        </span>
      {/if}
    </button>
    {#if open}
      <label class="title">
        <span class="sr-only">{m.builder_item_title({ n })}</span>
        <input
          bind:this={title}
          type="text"
          bind:value={row.item.title}
          oninput={() => session.changed()}
          placeholder={m.builder_item_untitled({ n })}
          maxlength={session.limits.title_max}
          autocomplete="off"
        />
      </label>
    {:else}
      <button type="button" class="summary" aria-expanded="false" onclick={() => void openTitle()}>
        <span class="name">{row.item.title || m.builder_item_untitled({ n })}</span>
        <span class="state" class:failed={summary.failed}>{summary.text}</span>
      </button>
    {/if}
    <Button
      iconOnly
      icon={open ? "up" : "chevron"}
      variant="quiet"
      label={open ? m.builder_item_less({ n }) : m.builder_item_more({ n })}
      onclick={() => ontoggle(!open)}
    />
  </div>
  {#if row.progress !== null && !open}<progress max="1" value={row.progress} aria-hidden="true"
    ></progress>{/if}
  {#if picking}<IconPicker {session} {row} {n} onclose={() => (picking = false)} />{/if}
  {#if open}<BuilderItemBody {session} {row} {index} {last} />{/if}
</li>

<style>
  li {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: 0.5rem;
    padding: 0.35rem 0.4rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
    background: var(--bg-surface);
  }
  li.flagged {
    border-color: var(--status-error);
  }
  /* The dragged row rides above the others and follows the finger at once. */
  li.dragging {
    position: relative;
    z-index: 3;
    border-color: var(--accent-kit);
    box-shadow: 0 6px 16px -6px var(--illustration-shadow);
    transition: none;
  }
  /* The rows a dragged one passes step aside. */
  li.sliding {
    transition: transform 120ms ease;
  }
  @media (prefers-reduced-motion: reduce) {
    li.sliding {
      transition: none;
    }
  }
  .head {
    display: grid;
    grid-template-columns: auto var(--hit-target) minmax(0, 1fr) auto;
    align-items: center;
    gap: 0.25rem;
  }
  .grip {
    display: grid;
    place-items: center;
    width: var(--hit-target);
    height: var(--hit-target);
    margin-inline: -0.3rem -0.15rem; /* a full-size target that takes little of the line */
    border-radius: var(--radius-sm);
    color: var(--text-secondary);
    cursor: grab;
    touch-action: none; /* a drag that starts here moves the chapter, not the page */
    user-select: none;
    -webkit-user-select: none;
    -webkit-touch-callout: none; /* a long press starts a drag, not the phone's own menu */
  }
  .dragging .grip {
    cursor: grabbing;
  }
  .icon {
    position: relative;
    display: grid;
    place-items: center;
    width: var(--hit-target);
    height: var(--hit-target);
    border: 1px dashed var(--border-subtle);
    border-radius: var(--radius-md);
    color: var(--text-secondary);
  }
  .web {
    position: absolute;
    right: -0.3rem;
    bottom: -0.3rem;
    display: grid;
    place-items: center;
    border-radius: var(--radius-sm);
    background: var(--bg-surface);
  }
  .web.alone {
    position: static;
  }
  .numeral {
    display: grid;
    opacity: 0.55;
  }
  .drawn {
    max-width: 100%;
    overflow: hidden;
    font-weight: 700;
    font-size: 0.85rem;
    opacity: 0.7;
  }
  .summary {
    display: grid;
    align-content: center;
    min-width: 0;
    min-height: var(--hit-target);
    padding-inline: 0.25rem;
    border-radius: var(--radius-sm);
    text-align: left;
  }
  .name,
  .state {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .name {
    font-weight: 600;
  }
  .state {
    color: var(--text-secondary);
    font-size: 0.8rem;
  }
  .state.failed {
    color: var(--status-error);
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
  progress {
    width: 100%;
    height: 0.25rem;
    accent-color: var(--accent-kit);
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
