<script lang="ts">
  import { onMount } from "svelte";
  import type { DataSummary } from "../api/types.gen";
  import { getReconnect } from "../app-session";
  import { forgetCovers } from "../card-scan/print-store";
  import { disconnectAccount, getDataSummary } from "../data-privacy";
  import { go } from "../navigation";
  import { m } from "../paraglide/messages.js";
  import Button from "./Button.svelte";
  import DeleteDataCard from "./DeleteDataCard.svelte";
  import ForgetPlayerCard from "./ForgetPlayerCard.svelte";
  import Notice from "./Notice.svelte";
  import ResetDataSheet from "./ResetDataSheet.svelte";

  let {
    players,
    studio = false,
    linked,
    studioLinked = false,
  }: {
    players: boolean;
    studio?: boolean;
    linked: boolean;
    studioLinked?: boolean;
  } = $props();

  const reconnect = getReconnect();

  let summary = $state<DataSummary | null>(null);
  let disconnectTarget = $state<"players" | "studio" | null>(null);
  let disconnectBusy = $state(false);
  let disconnectNotice = $state("");
  let disconnectError = $state("");
  let resetOpen = $state(false);
  let resetDone = $state(false);

  const playerList = $derived(summary?.players ?? []);

  async function refreshSummary() {
    try {
      summary = await getDataSummary();
    } catch {
      // Keep the page usable even if summary load fails transiently.
    }
  }

  async function confirmDisconnect() {
    if (!disconnectTarget) return;
    disconnectBusy = true;
    disconnectError = "";
    const app = disconnectTarget;
    try {
      await disconnectAccount(app);
      if (app === "players") await forgetCovers();
      disconnectTarget = null;
      disconnectNotice = m.data_disconnect_done_local();
      reconnect.refresh();
    } catch {
      disconnectError = m.data_action_failed();
    } finally {
      disconnectBusy = false;
    }
  }

  onMount(() => {
    void refreshSummary();
  });
</script>

<div class="data-page">
  {#if resetDone}
    <Notice tone="warn">{m.data_reset_restarting()}</Notice>
  {/if}

  <div class="privacy-bar">
    <p class="muted">{m.data_privacy_link_help()}</p>
    <Button
      variant="quiet"
      icon="info"
      label={m.settings_row_privacy()}
      onclick={() => go("/settings/privacy")}
    />
  </div>

  <DeleteDataCard {players} {playerList} ondone={refreshSummary} />

  {#if players && playerList.length > 0}
    <ForgetPlayerCard {playerList} ondone={refreshSummary} />
  {/if}

  <section class="card" aria-labelledby="disconnect-heading">
    <h3 id="disconnect-heading">{m.data_disconnect_heading()}</h3>
    <p class="muted">{m.data_disconnect_help()}</p>

    {#if (!players || !linked) && (!studio || !studioLinked)}
      <p class="muted">{m.data_disconnect_none()}</p>
    {:else if disconnectTarget}
      <div class="preview-box">
        <p>
          {disconnectTarget === "players"
            ? m.data_disconnect_confirm_players()
            : m.data_disconnect_confirm_studio()}
        </p>
        <div class="actions">
          <Button
            variant="danger"
            label={m.data_disconnect_confirm_action()}
            pending={disconnectBusy}
            onclick={() => void confirmDisconnect()}
          />
          <Button
            variant="quiet"
            label={m.data_cancel()}
            disabled={disconnectBusy}
            onclick={() => (disconnectTarget = null)}
          />
        </div>
      </div>
    {:else}
      <div class="actions">
        {#if players && linked}
          <Button
            variant="secondary"
            label={m.data_disconnect_players()}
            onclick={() => {
              disconnectNotice = "";
              disconnectError = "";
              disconnectTarget = "players";
            }}
          />
        {/if}
        {#if studio && studioLinked}
          <Button
            variant="secondary"
            label={m.data_disconnect_studio()}
            onclick={() => {
              disconnectNotice = "";
              disconnectError = "";
              disconnectTarget = "studio";
            }}
          />
        {/if}
      </div>
    {/if}

    {#if disconnectNotice}<Notice tone="info">{disconnectNotice}</Notice>{/if}
    {#if disconnectError}<Notice tone="error">{disconnectError}</Notice>{/if}
  </section>

  <section class="card danger-card" aria-labelledby="reset-data-heading">
    <h3 id="reset-data-heading">{m.data_reset_heading()}</h3>
    <p class="muted">{m.data_reset_help()}</p>
    <div class="actions">
      <Button
        variant="danger"
        label={m.data_reset_open()}
        disabled={resetDone}
        onclick={() => (resetOpen = true)}
      />
    </div>
  </section>
</div>

{#if resetOpen}
  <ResetDataSheet
    {players}
    {studio}
    onclose={() => (resetOpen = false)}
    ondone={() => {
      resetOpen = false;
      resetDone = true;
    }}
  />
{/if}

<style>
  .data-page {
    display: grid;
    gap: 1rem;
  }
  .privacy-bar {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 0.5rem;
    padding: 0.75rem 1rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
    background: var(--bg-surface);
  }
  .card {
    display: grid;
    gap: 0.75rem;
    padding: 1rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
    background: var(--bg-surface);
  }
  .danger-card {
    border-color: color-mix(in srgb, var(--status-error) 40%, var(--border-subtle));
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
