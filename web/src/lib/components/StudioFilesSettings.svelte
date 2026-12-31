<script lang="ts">
  // Settings for Studio files: whether this server keeps Studio's working files, how
  // much it may keep, and what it keeps now. On with no limit until the parent changes it;
  // a server whose deployment turned it off (a hosted Studio) says so instead.
  import { onMount } from "svelte";
  import { m } from "../paraglide/messages.js";
  import type { StudioMediaList } from "../api/types.gen";
  import { forgetKeeping, getMedia, mediaSize, saveMediaSettings } from "../studio-media";
  import Button from "./Button.svelte";
  import Notice from "./Notice.svelte";
  import StudioFiles from "./StudioFiles.svelte";

  const GB = 1 << 30;
  let list = $state<StudioMediaList | null>(null),
    failed = $state(false),
    saving = $state(false),
    saved = $state(false),
    browsing = $state(false);
  let enabled = $state(true),
    limited = $state(false),
    limitGB = $state(10);
  const id = $props.id();

  async function load() {
    try {
      list = await getMedia();
      enabled = list.enabled;
      limited = list.limit_bytes > 0;
      if (limited) limitGB = Math.round((list.limit_bytes / GB) * 10) / 10;
    } catch {
      failed = true;
    }
  }
  onMount(() => {
    void load();
  });

  async function save() {
    saving = true;
    saved = false;
    failed = false;
    try {
      list = await saveMediaSettings(enabled, limited ? Math.max(1, Math.round(limitGB * GB)) : 0);
      forgetKeeping();
      saved = true;
    } catch {
      failed = true;
    } finally {
      saving = false;
    }
  }
</script>

<section class="panel" aria-labelledby={id + "-title"}>
  <h3 id={id + "-title"}>{m.media_settings_title()}</h3>
  <p class="hint">{m.media_settings_help()}</p>
  {#if failed}<Notice tone="error">{m.media_failed()}</Notice>{/if}
  {#if list && !list.available}
    <Notice>{m.media_unavailable()}</Notice>
  {:else if list}
    <label class="check">
      <input type="checkbox" bind:checked={enabled} />
      {m.media_settings_keep()}
    </label>
    <label class="check">
      <input type="checkbox" bind:checked={limited} disabled={!enabled} />
      {m.media_settings_limited()}
    </label>
    {#if limited && enabled}
      <label class="field" for={id + "-limit"}>
        {m.media_settings_limit()}
        <input
          id={id + "-limit"}
          type="number"
          min="0.1"
          step="0.1"
          inputmode="decimal"
          bind:value={limitGB}
        />
      </label>
    {/if}
    <p class="hint">
      {list.limit_bytes
        ? m.media_usage_limit({
            used: mediaSize(list.used_bytes),
            limit: mediaSize(list.limit_bytes),
          })
        : m.media_usage({ used: mediaSize(list.used_bytes) })}
    </p>
    <div class="actions">
      <Button
        variant="primary"
        label={m.media_settings_save()}
        pending={saving}
        onclick={() => void save()}
      />
      <Button label={m.media_settings_browse()} onclick={() => (browsing = true)} />
      {#if saved}<span class="hint" role="status">{m.media_settings_saved()}</span>{/if}
    </div>
  {:else if !failed}<p class="hint" role="status">{m.builder_loading()}</p>{/if}
</section>
{#if browsing}<StudioFiles
    onclose={() => {
      browsing = false;
      void load();
    }}
  />{/if}

<style>
  .panel {
    display: grid;
    gap: 0.75rem;
    padding: 1rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-lg);
    background: var(--bg-surface);
  }
  h3 {
    font-family: var(--font-heading);
    font-size: 1.1rem;
    font-weight: 700;
  }
  .hint {
    color: var(--text-secondary);
    font-size: 0.9rem;
  }
  .check {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    min-height: var(--hit-target);
  }
  .check input {
    width: 1.2rem;
    height: 1.2rem;
    accent-color: var(--accent-kit);
  }
  .field {
    display: grid;
    gap: 0.3rem;
    max-width: 12rem;
    font-size: 0.9rem;
  }
  .field input {
    min-height: var(--hit-target);
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
    background: var(--bg-surface);
    color: var(--text-primary);
    padding: 0.4rem 0.6rem;
    font-size: 1rem;
  }
  .actions {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.5rem;
  }
</style>
