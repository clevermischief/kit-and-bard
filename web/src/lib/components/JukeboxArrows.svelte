<script lang="ts">
  // Up and down arrows for a jukebox list. An arrow is greyed out when there is
  // nothing more that way. After a press both rest for a moment, greyed, while the pressed
  // one fills back up, so a child's quick second tap does not skip a screen.
  // look: "rail" is the big pair beside the cards (?arrows=on), "side" sits beside a short
  // list such as the chapters, "bar" is the small pair in the browsing bar, and "bottom" is a
  // tall pair under the cards in columns, up on the left half and down on the right.
  import { ARROW_REST_MS } from "../jukebox-scroll";
  import { m } from "../paraglide/messages.js";
  import Icon from "./Icon.svelte";

  let {
    start,
    end,
    look,
    onturn,
  }: {
    start: boolean;
    end: boolean;
    look: "rail" | "side" | "bar" | "bottom";
    onturn: (direction: 1 | -1) => void;
  } = $props();
  let resting = $state<0 | 1 | -1>(0);
  let timer: ReturnType<typeof setTimeout> | undefined;
  $effect(() => () => clearTimeout(timer));

  function press(direction: 1 | -1) {
    if (resting !== 0 || (direction < 0 ? start : end)) return;
    onturn(direction);
    resting = direction;
    clearTimeout(timer);
    timer = setTimeout(() => {
      resting = 0;
    }, ARROW_REST_MS);
  }
</script>

<div class={`arrows ${look}`} style={`--arrow-rest:${ARROW_REST_MS}ms`}>
  <button
    type="button"
    class="arrow"
    class:resting={resting !== 0}
    class:filling={resting < 0}
    aria-label={m.jukebox_page_scroll_up()}
    disabled={start}
    aria-disabled={resting !== 0 || undefined}
    onclick={() => press(-1)}
  >
    <Icon name="up" size={look === "rail" || look === "bottom" ? "2.4rem" : "1.4rem"} />
  </button>
  <button
    type="button"
    class="arrow down"
    class:resting={resting !== 0}
    class:filling={resting > 0}
    aria-label={m.jukebox_page_scroll_down()}
    disabled={end}
    aria-disabled={resting !== 0 || undefined}
    onclick={() => press(1)}
  >
    <Icon name="chevron" size={look === "rail" || look === "bottom" ? "2.4rem" : "1.4rem"} />
  </button>
</div>

<style>
  .arrows {
    display: flex;
    gap: 0.4rem;
  }
  .arrow {
    position: relative;
    overflow: hidden;
    display: grid;
    place-items: center;
    padding: 0;
    border: 0;
    background: var(--bg-surface-raised);
    color: var(--text-primary);
    cursor: pointer;
    touch-action: manipulation;
    transition: opacity 0.15s;
  }
  .arrow > :global(*) {
    position: relative;
    z-index: 1;
  }
  .arrow:disabled {
    opacity: 0.25;
    cursor: default;
  }
  .arrow.resting:not(:disabled) {
    opacity: 0.45;
    cursor: default;
  }
  /* The pressed arrow fills back up while it rests; full means ready again. */
  .arrow.filling::before {
    content: "";
    position: absolute;
    inset: 0;
    background: color-mix(in srgb, var(--accent-kit) 35%, transparent);
    transform-origin: bottom;
    animation: refill var(--arrow-rest) linear forwards;
  }
  .arrow.down.filling::before {
    transform-origin: top;
  }
  @keyframes refill {
    from {
      transform: scaleY(0);
    }
    to {
      transform: scaleY(1);
    }
  }
  .arrow:focus-visible {
    outline: 3px solid var(--accent-bard);
    outline-offset: -3px;
  }
  .arrow:active:not(:disabled):not(.resting) {
    transform: scale(0.94);
  }

  /* Beside the cards: one big arrow at the top and one at the bottom, the full height apart. */
  .rail {
    flex-direction: column;
    justify-content: space-between;
    height: 100%;
  }
  .rail .arrow {
    width: 4.5rem;
    flex: 0 1 9rem;
    min-height: 4rem;
    border-radius: var(--radius-lg);
  }
  /* Under the cards: two wide, tall halves a thumb can find while the hand holds the screen. */
  .bottom .arrow {
    flex: 1 1 0;
    height: clamp(4.5rem, 14vh, 7rem);
    border-radius: var(--radius-lg);
  }
  .side {
    flex-direction: column;
    justify-content: space-between;
    height: 100%;
    gap: 0.3rem;
  }
  .side .arrow {
    width: 2.75rem;
    flex: 1 1 0;
    min-height: 2.5rem;
    max-height: 4rem;
    border-radius: var(--radius-md);
  }
  .bar .arrow {
    width: var(--hit-target);
    height: var(--hit-target);
    border: 1px solid var(--border-subtle);
    border-radius: 999px;
    background: var(--bg-surface);
  }
  @media (max-width: 40rem) {
    .side {
      flex-direction: row;
    }
    .side .arrow {
      min-height: 0;
      width: 2.4rem;
    }
    .bar {
      display: none;
    }
    .rail .arrow {
      width: 3.5rem;
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .arrow.filling::before {
      animation: none;
      transform: scaleY(1);
    }
    .arrow {
      transition: none;
    }
  }
</style>
