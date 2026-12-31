<script lang="ts">
  import { m } from "../paraglide/messages.js";
  import Icon from "./Icon.svelte";
  let {
    fronts,
    camera,
    nfc,
    busy,
    full,
    intro,
    choose,
    take,
    live,
    tap,
    paste,
  }: {
    fronts: string[];
    camera: boolean;
    nfc: boolean;
    busy: boolean;
    full: boolean;
    intro: boolean;
    choose: () => void;
    take: () => void;
    live: () => void;
    tap: (many: boolean) => void;
    paste: () => void;
  } = $props();
</script>

{#if intro}
  <div class="intro">
    <div>
      <h3>{m.scan_picker_title()}</h3>
      <p>{m.scan_picker_help()}</p>
    </div>
    <div class="stack" aria-hidden="true">
      {#each [0, 1, 2] as n (n)}
        <span>
          {#if fronts[n]}<img src={fronts[n]} alt="" />{:else}<Icon
              name="music"
              size="1.4rem"
            />{/if}
        </span>
      {/each}
    </div>
  </div>
{/if}
<section>
  <h4>{m.scan_camera_group()}</h4>
  <div class="methods">
    <button disabled={busy} onclick={choose}><Icon name="grid" />{m.scan_choose()}</button>
    <button disabled={busy} onclick={take}><Icon name="camera" />{m.scan_take()}</button>
    {#if camera}<button disabled={busy || full} onclick={live}>
        <Icon name="scan" />{m.scan_live_open()}
      </button>{/if}
  </div>
</section>
{#if nfc}<section>
    <h4>{m.scan_nfc_group()}</h4>
    <div class="methods">
      <button disabled={busy} onclick={() => tap(false)}>
        <Icon name="phone" />{m.scan_tap_one()}
      </button>
      <button disabled={busy || full} onclick={() => tap(true)}>
        <Icon name="library" />{m.scan_tap_many()}
      </button>
    </div>
  </section>{/if}
<button class="paste" disabled={busy} onclick={paste}><Icon name="link" />{m.scan_paste()}</button>

<style>
  .intro {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 1rem;
    margin: 0 0 1rem;
    padding: clamp(1rem, 4vw, 2rem);
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-lg);
    background: linear-gradient(
      120deg,
      var(--bg-surface-raised),
      color-mix(in srgb, var(--accent-kit) 12%, var(--bg-surface))
    );
    overflow: hidden;
  }
  h3 {
    margin: 0;
    color: var(--text-primary);
    font-size: clamp(1.25rem, 4vw, 1.8rem);
    line-height: 1.12;
  }
  p {
    margin: 0.45rem 0 0;
    color: var(--text-secondary);
    max-width: 30ch;
  }
  .stack {
    position: relative;
    flex: 0 0 clamp(5rem, 20vw, 8rem);
    height: clamp(5rem, 20vw, 8rem);
  }
  .stack span {
    position: absolute;
    inset: 6% 21%;
    display: grid;
    place-items: center;
    border-radius: 0.35rem;
    border: 2px solid var(--bg-surface);
    color: var(--text-on-accent);
    background: var(--accent-kit);
    overflow: hidden;
    transform: rotate(-17deg) translateX(-24%);
  }
  .stack span:nth-child(2) {
    background: var(--accent-bard);
    transform: rotate(16deg) translateX(24%);
  }
  .stack span:last-child {
    transform: translateY(4%);
  }
  .stack img {
    width: 100%;
    height: 100%;
    object-fit: cover;
  }
  section {
    margin-block: 0.85rem;
  }
  h4 {
    font-size: 0.88rem;
    font-weight: 650;
    color: var(--text-secondary);
    margin: 0 0 0.35rem;
  }
  .paste {
    border-color: transparent;
    background: none;
    color: var(--accent-kit);
    padding-inline: 0.15rem;
  }
  .methods {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(100%, 8.5rem), 1fr));
    gap: 0.5rem;
  }
  button {
    display: flex;
    align-items: center;
    justify-content: flex-start;
    gap: 0.5rem;
    text-align: start;
    min-height: var(--hit-target);
    padding: 0.7rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-sm);
    color: var(--text-primary);
    background: var(--bg-surface);
  }
  button:disabled {
    opacity: 0.55;
  }
</style>
