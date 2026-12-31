<script lang="ts">
  import type { DataSummaryPlayer, ForgetPlayerPreview } from "../api/types.gen";
  import { applyForgetPlayer, previewForgetPlayer } from "../data-privacy";
  import { m } from "../paraglide/messages.js";
  import Button from "./Button.svelte";
  import Notice from "./Notice.svelte";

  let {
    playerList,
    ondone,
  }: {
    playerList: DataSummaryPlayer[];
    ondone: () => Promise<void>;
  } = $props();

  let playerId = $state("");
  let preview = $state<ForgetPlayerPreview | null>(null);
  let busy = $state(false);
  let notice = $state("");
  let errorText = $state("");

  $effect(() => {
    if (playerList.length > 0 && !playerList.some((p) => p.id === playerId)) {
      playerId = playerList[0]?.id ?? "";
    }
  });

  async function runPreview() {
    if (!playerId) return;
    busy = true;
    notice = "";
    errorText = "";
    try {
      preview = await previewForgetPlayer(playerId);
    } catch {
      errorText = m.data_action_failed();
    } finally {
      busy = false;
    }
  }

  async function confirmForget() {
    if (!preview) return;
    busy = true;
    errorText = "";
    try {
      const result = await applyForgetPlayer(preview.token);
      preview = null;
      notice = m.data_forget_done({ name: result.name });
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

<section class="card" aria-labelledby="forget-player-heading">
  <h3 id="forget-player-heading">{m.data_forget_heading()}</h3>
  <p class="muted">{m.data_forget_help()}</p>

  <label class="field">
    <span>{m.data_forget_player_label()}</span>
    <select
      bind:value={playerId}
      onchange={() => {
        preview = null;
        errorText = "";
      }}
      disabled={busy}
    >
      {#each playerList as p (p.id)}
        <option value={p.id}>{p.name}</option>
      {/each}
    </select>
  </label>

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
      <p>
        {m.data_forget_preview_summary({
          name: preview.name,
          history: String(preview.history_count),
          battery: String(preview.battery_count),
          bookmarks: String(preview.bookmark_count),
          snapshots: String(preview.snapshot_count),
        })}
      </p>
      <p class="muted">
        {m.data_forget_preview_links({
          listeners: String(preview.listener_links),
          routines: String(preview.routine_links),
          keys: String(preview.api_key_links),
        })}
      </p>
      <p class="muted">{m.data_forget_yoto_note()}</p>
      <div class="actions">
        <Button
          variant="danger"
          label={m.data_forget_confirm_action()}
          pending={busy}
          onclick={() => void confirmForget()}
        />
        <Button
          variant="quiet"
          label={m.data_cancel()}
          disabled={busy}
          onclick={() => (preview = null)}
        />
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
