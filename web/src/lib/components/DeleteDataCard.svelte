<script lang="ts">
  import { onMount } from "svelte";
  import type { DataDeletePreview, DataSummaryPlayer } from "../api/types.gen";
  import {
    applyDeleteData,
    formatOldestDate,
    formatStorageBytes,
    previewDeleteData,
    type DeleteDataKind,
  } from "../data-privacy";
  import { m } from "../paraglide/messages.js";
  import Button from "./Button.svelte";
  import Notice from "./Notice.svelte";

  let {
    players,
    playerList,
    ondone,
  }: {
    players: boolean;
    playerList: DataSummaryPlayer[];
    ondone: () => Promise<void>;
  } = $props();

  let kind = $state<DeleteDataKind>("artwork");
  let playerId = $state("");
  let preview = $state<DataDeletePreview | null>(null);
  let busy = $state(false);
  let notice = $state("");
  let errorText = $state("");

  onMount(() => {
    if (players) kind = "history";
  });

  $effect(() => {
    if (!players && kind !== "artwork") kind = "artwork";
  });

  function clearPreview() {
    preview = null;
    errorText = "";
  }

  async function runPreview() {
    busy = true;
    notice = "";
    errorText = "";
    try {
      preview = await previewDeleteData(kind, kind === "artwork" ? "" : playerId);
    } catch {
      errorText = m.data_action_failed();
    } finally {
      busy = false;
    }
  }

  async function confirmDelete() {
    if (!preview) return;
    busy = true;
    errorText = "";
    try {
      const result = await applyDeleteData(preview.token);
      preview = null;
      notice =
        result.kind === "artwork"
          ? m.data_delete_artwork_done({ count: String(result.deleted) })
          : m.data_delete_done({ count: String(result.deleted) });
      await ondone();
    } catch (error) {
      preview = null;
      errorText =
        error instanceof Error && error.message === "invalid_token"
          ? m.data_action_expired()
          : m.data_action_failed();
    } finally {
      busy = false;
    }
  }
</script>

<section class="card" aria-labelledby="delete-kind-heading">
  <h3 id="delete-kind-heading">{m.data_delete_heading()}</h3>
  <p class="muted">{m.data_delete_help()}</p>

  <div class="fields">
    <label class="field">
      <span>{m.data_delete_kind_label()}</span>
      <select bind:value={kind} onchange={clearPreview} disabled={busy}>
        {#if players}<option value="history">{m.data_delete_kind_history()}</option>{/if}
        {#if players}<option value="battery">{m.data_delete_kind_battery()}</option>{/if}
        <option value="artwork">{m.data_delete_kind_artwork()}</option>
      </select>
    </label>

    {#if kind !== "artwork" && playerList.length > 0}
      <label class="field">
        <span>{m.data_delete_scope_label()}</span>
        <select bind:value={playerId} onchange={clearPreview} disabled={busy}>
          <option value="">{m.data_delete_scope_all()}</option>
          {#each playerList as p (p.id)}
            <option value={p.id}>{p.name}</option>
          {/each}
        </select>
      </label>
    {/if}
  </div>

  {#if !preview}
    <div class="actions">
      <Button
        variant="secondary"
        label={m.data_preview_action()}
        pending={busy}
        onclick={() => void runPreview()}
      />
    </div>
  {:else}
    <div class="preview-box">
      {#if preview.count === 0}
        <p>{m.data_delete_preview_empty()}</p>
      {:else if preview.kind === "artwork"}
        <p>
          {m.data_delete_preview_artwork({
            count: String(preview.count),
            size: formatStorageBytes(preview.bytes),
          })}
        </p>
      {:else}
        <p>{m.data_delete_preview_summary({ count: String(preview.count) })}</p>
        {#if preview.player_name}
          <p class="muted">{m.data_delete_preview_player({ name: preview.player_name })}</p>
        {/if}
        {#if preview.oldest_at > 0}
          <p class="muted">
            {m.privacy_count_oldest({ date: formatOldestDate(preview.oldest_at) })}
          </p>
        {/if}
      {/if}
      <p class="muted">{m.data_delete_exports_note()}</p>
      <div class="actions">
        <Button
          variant="danger"
          label={m.data_delete_confirm_action()}
          disabled={preview.count === 0}
          pending={busy}
          onclick={() => void confirmDelete()}
        />
        <Button variant="quiet" label={m.data_cancel()} disabled={busy} onclick={clearPreview} />
      </div>
    </div>
  {/if}

  {#if notice}<Notice tone="ok">{notice}</Notice>{/if}
  {#if errorText}<Notice tone="error">{errorText}</Notice>{/if}
</section>

<style>
  .card {
    display: grid;
    gap: 0.75rem;
    padding: 1rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
    background: var(--bg-surface);
  }
  h3 {
    font-family: var(--font-heading);
    font-size: 1.05rem;
    font-weight: 700;
  }
  .muted {
    color: var(--text-secondary);
    font-size: 0.9rem;
  }
  .fields {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(12rem, 1fr));
    gap: 0.75rem;
  }
  .field {
    display: grid;
    gap: 0.35rem;
    font-size: 0.9rem;
    font-weight: 600;
  }
  select {
    min-height: var(--hit-target);
    padding: 0.5rem 0.75rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
    background: var(--bg-surface-raised);
    color: var(--text-primary);
    font: inherit;
  }
  .preview-box {
    display: grid;
    gap: 0.5rem;
    padding: 0.85rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
    background: var(--bg-surface-raised);
  }
  .actions {
    display: flex;
    flex-wrap: wrap;
    gap: 0.6rem;
  }
</style>
