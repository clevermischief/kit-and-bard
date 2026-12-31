<script lang="ts">
  // Top strip mounted only on demo.kitandbard.com and studio.kitandbard.com.
  import type { HostedStudioState } from "../hosted-studio/state";
  import { m } from "../paraglide/messages.js";

  let {
    mode,
    onreset,
    onsample,
    studio,
    ready = true,
  }: {
    mode: "demo" | "studio";
    studio?: HostedStudioState;
    ready?: boolean;
    onreset?: () => void;
    onsample?: () => Promise<void> | void;
  } = $props();

  let sampleStatus = $state("");
  let sampleBusy = $state(false);

  async function addSample() {
    if (!onsample || sampleBusy) return;
    sampleBusy = true;
    sampleStatus = "";
    try {
      await onsample();
      sampleStatus = m.hosted_banner_studio_sample_added();
    } catch {
      sampleStatus = m.hosted_save_failed();
    } finally {
      sampleBusy = false;
    }
  }
</script>

<aside
  class="hosted-bar"
  aria-label={mode === "demo" ? m.hosted_banner_demo_label() : m.hosted_banner_studio_label()}
>
  <div class="hosted-bar-inner">
    <span class="hosted-bar-text">
      {mode === "demo" ? m.hosted_banner_demo_label() : m.hosted_banner_studio_label()}
    </span>
    <div class="hosted-bar-actions">
      {#if mode === "demo"}
        <a class="hosted-bar-link" href="/jukebox/demo">{m.hosted_banner_demo_jukebox()}</a>
        {#if onreset}
          <button type="button" class="hosted-bar-btn" onclick={onreset}>
            {m.hosted_banner_demo_reset()}
          </button>
        {/if}
      {:else if onsample && ready}
        <button type="button" class="hosted-bar-btn" disabled={sampleBusy} onclick={addSample}>
          {sampleStatus || m.hosted_banner_studio_sample()}
        </button>
      {/if}
      <a class="hosted-bar-link" href="https://kitandbard.com">{m.hosted_banner_home()}</a>
    </div>
  </div>
  {#if studio}
    {#await import("./BrowserFiles.svelte") then { default: BrowserFiles }}
      <BrowserFiles {studio} {ready} />
    {/await}
  {/if}
</aside>

<style>
  .hosted-bar {
    background: var(--bg-surface-raised);
    border-bottom: 1px solid var(--border-subtle);
    color: var(--text-primary);
    font-size: 0.875rem;
  }

  .hosted-bar-inner {
    max-width: 72rem;
    margin-inline: auto;
    padding: 0.45rem 1rem;
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 0.5rem 1rem;
  }

  .hosted-bar-text {
    color: var(--text-secondary);
    font-weight: 500;
  }

  .hosted-bar-actions {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.5rem;
  }

  .hosted-bar-btn,
  .hosted-bar-link {
    min-height: var(--hit-target);
    display: inline-flex;
    align-items: center;
    padding: 0.25rem 0.7rem;
    border-radius: var(--radius-sm);
    font-weight: 600;
    text-decoration: none;
    color: var(--text-primary);
    background: var(--bg-surface);
    border: 1px solid var(--border-subtle);
    cursor: pointer;
  }

  .hosted-bar-btn:focus-visible,
  .hosted-bar-link:focus-visible {
    outline: 2px solid var(--focus-ring);
    outline-offset: 2px;
  }
</style>
