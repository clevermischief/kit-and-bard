<script lang="ts">
  // The picker's icons as tiles. Near-identical variants sit together in one tinted
  // group; more tiles appear as the parent scrolls.
  import { m } from "../paraglide/messages.js";
  import type { BuilderIconChoice } from "../api/types.gen";
  import { iconName } from "../icon-picker";
  import PixelIcon from "./PixelIcon.svelte";

  const BATCH = 80;
  let {
    icons,
    selected,
    onpick,
  }: { icons: BuilderIconChoice[]; selected: string; onpick: (icon: BuilderIconChoice) => void } =
    $props();
  let limit = $state(BATCH);

  $effect(() => {
    void icons;
    limit = BATCH;
  });

  function loadAhead(node: HTMLElement) {
    const observer = new IntersectionObserver(
      (entries) => {
        if (entries.some((e) => e.isIntersecting)) limit = Math.min(icons.length, limit + BATCH);
      },
      { rootMargin: "280px" },
    );
    observer.observe(node);
    return { destroy: () => observer.disconnect() };
  }

  // segments keeps the server's order and puts each variant group's members in one segment.
  const segments = $derived.by(() => {
    const out: { group: number; icons: BuilderIconChoice[] }[] = [];
    for (const icon of icons.slice(0, limit)) {
      const last = out.at(-1);
      if (icon.group !== 0 && last?.group === icon.group) last.icons.push(icon);
      else out.push({ group: icon.group, icons: [icon] });
    }
    return out;
  });

  function label(icon: BuilderIconChoice): string {
    const base = iconName(icon) || m.icon_picker_tile_unnamed();
    return `${base} · ${icon.count === 1 ? m.card_history_one_use() : m.card_history_uses({ count: icon.count })}`;
  }
  const isSelected = (icon: BuilderIconChoice) =>
    selected !== "" && (icon.ref === selected || icon.same_as.includes(selected));
</script>

<ul class="grid">
  {#each segments as segment (segment.icons[0]?.ref)}
    <li class:variants={segment.icons.length > 1}>
      {#if segment.icons.length > 1}<span class="sr-only">
          {m.icon_picker_variants({ count: segment.icons.length })}
        </span>{/if}
      {#each segment.icons as icon (icon.ref)}
        <button
          type="button"
          class="tile"
          class:selected={isSelected(icon)}
          aria-pressed={isSelected(icon)}
          title={label(icon)}
          aria-label={label(icon)}
          onclick={() => onpick(icon)}
        >
          {#if icon.image_url}<PixelIcon src={icon.image_url} size={32} lazy />{:else}<span
              class="blank"
              aria-hidden="true"
            ></span>{/if}
          {#if icon.frames > 1}<span class="badge">{m.icon_picker_animated()}</span>
          {:else if icon.width && (icon.width !== 16 || icon.height !== 16)}<span class="badge">
              {icon.width}×{icon.height}
            </span>{/if}
          <span class="uses">
            {icon.count === 1
              ? m.card_history_one_use()
              : m.card_history_uses({ count: icon.count })}
          </span>
          <span class="tip" aria-hidden="true">
            {iconName(icon) || m.icon_picker_tile_unnamed()}
          </span>
        </button>
      {/each}
    </li>
  {/each}
</ul>
{#if icons.length > limit}
  {#key limit}<div use:loadAhead class="sentinel"></div>{/key}
{/if}

<style>
  .grid {
    display: flex;
    flex-wrap: wrap;
    gap: 0.35rem;
    list-style: none;
    padding: 0;
    margin: 0;
  }
  li {
    display: flex;
    flex-wrap: wrap;
    gap: 0.35rem;
  }
  li.variants {
    padding: 0.2rem;
    border: 1px dashed var(--border-subtle);
    border-radius: var(--radius-md);
    background: var(--bg-page);
  }
  .tile {
    position: relative;
    display: grid;
    place-items: center;
    min-width: var(--hit-target);
    min-height: calc(var(--hit-target) + 1rem);
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
    background: var(--bg-surface);
  }
  .tile.selected {
    outline: 3px solid var(--accent-kit);
    outline-offset: 1px;
  }
  .blank {
    width: 32px;
    height: 32px;
  }
  .badge {
    position: absolute;
    right: -0.2rem;
    bottom: -0.35rem;
    padding: 0 0.2rem;
    border-radius: var(--radius-sm);
    background: var(--bg-surface);
    border: 1px solid var(--border-subtle);
    color: var(--text-secondary);
    font-size: 0.6rem;
    line-height: 1.3;
  }
  .uses {
    color: var(--text-secondary);
    font-size: 0.73rem;
  }
  .sentinel {
    height: 1px;
  }
  .tip {
    display: none;
    position: absolute;
    z-index: 2;
    bottom: 100%;
    padding: 0.3rem 0.5rem;
    width: max-content;
    max-width: 10rem;
    overflow-wrap: anywhere;
    border-radius: var(--radius-sm);
    background: var(--bg-surface-raised);
    color: var(--text-primary);
    border: 1px solid var(--border-subtle);
  }
  .tile:hover .tip,
  .tile:focus-visible .tip {
    display: block;
  }
  @media (hover: none) {
    .tip {
      display: block;
      position: static;
      max-width: 6rem;
      padding: 0 0.2rem;
      background: transparent;
      border: 0;
      font-size: 0.75rem;
    }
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
