<script lang="ts">
  import { forgetCovers } from "../card-scan/print-store";
  import { resetHouseholdData, resetPhraseMatches } from "../data-privacy";
  import { go } from "../navigation";
  import { m } from "../paraglide/messages.js";
  import { writeMemory } from "../setup-wizard";
  import Button from "./Button.svelte";
  import Notice from "./Notice.svelte";
  import Sheet from "./Sheet.svelte";

  let {
    players,
    studio = false,
    onclose,
    ondone,
  }: {
    players: boolean;
    studio?: boolean;
    onclose: () => void;
    ondone: () => void;
  } = $props();

  const expected = m.reset_confirm_phrase();
  let phrase = $state("");
  let busy = $state(false);
  let failed = $state(false);

  const ready = $derived(resetPhraseMatches(phrase, expected));

  const lines = $derived.by(() => {
    const items: { id: string; title: string; body: string }[] = [
      { id: "signin", title: m.reset_line_signin_title(), body: m.reset_line_signin_body() },
      { id: "library", title: m.reset_line_library_title(), body: m.reset_line_library_body() },
    ];
    if (players) {
      items.push(
        { id: "players", title: m.reset_line_players_title(), body: m.reset_line_players_body() },
        { id: "history", title: m.reset_line_history_title(), body: m.reset_line_history_body() },
        { id: "battery", title: m.reset_line_battery_title(), body: m.reset_line_battery_body() },
        {
          id: "bookmarks",
          title: m.reset_line_bookmarks_title(),
          body: m.reset_line_bookmarks_body(),
        },
        {
          id: "listeners",
          title: m.reset_line_listeners_title(),
          body: m.reset_line_listeners_body(),
        },
        {
          id: "routines",
          title: m.reset_line_routines_title(),
          body: m.reset_line_routines_body(),
        },
        {
          id: "jukeboxes",
          title: m.reset_line_jukeboxes_title(),
          body: m.reset_line_jukeboxes_body(),
        },
        { id: "alerts", title: m.reset_line_alerts_title(), body: m.reset_line_alerts_body() },
        {
          id: "commands",
          title: m.reset_line_commands_title(),
          body: m.reset_line_commands_body(),
        },
        {
          id: "snapshots",
          title: m.reset_line_snapshots_title(),
          body: m.reset_line_snapshots_body(),
        },
      );
    }
    if (studio) {
      items.push({
        id: "studio",
        title: m.reset_line_studio_title(),
        body: m.reset_line_studio_body(),
      });
    }
    items.push({
      id: "covers",
      title: m.reset_line_covers_title(),
      body: m.reset_line_covers_body(),
    });
    return items;
  });

  function backupFirst() {
    onclose();
    go("/settings/server");
  }

  async function confirmReset() {
    if (!ready || busy) return;
    busy = true;
    failed = false;
    try {
      await resetHouseholdData(phrase);
      await forgetCovers();
      writeMemory(globalThis.localStorage, "");
      ondone();
    } catch {
      failed = true;
    } finally {
      busy = false;
    }
  }
</script>

<Sheet title={m.reset_sheet_title()} size="wide" guard={() => busy} {onclose}>
  <div class="reset-body">
    <Notice tone="warn">{m.reset_sheet_intro()}</Notice>

    <section class="section">
      <h3>{m.reset_removed_heading()}</h3>
      <ul class="lines">
        {#each lines as line (line.id)}
          <li><strong>{line.title}:</strong> {line.body}</li>
        {/each}
      </ul>
    </section>

    <section class="section">
      <h3>{m.reset_kept_heading()}</h3>
      <p>{m.reset_kept_body()}</p>
    </section>

    <section class="section">
      <h3>{m.reset_elsewhere_heading()}</h3>
      <p>{m.reset_elsewhere_body()}</p>
    </section>

    <div class="backup-row">
      <Button variant="secondary" label={m.reset_backup_first()} onclick={backupFirst} />
    </div>

    <label class="confirm-field">
      <span>{m.reset_confirm_label({ phrase: expected })}</span>
      <input
        type="text"
        bind:value={phrase}
        autocomplete="off"
        autocapitalize="off"
        spellcheck="false"
        placeholder={expected}
        disabled={busy}
      />
    </label>

    {#if failed}<Notice tone="error">{m.data_action_failed()}</Notice>{/if}
  </div>

  {#snippet footer()}
    <div class="footer-actions">
      <Button variant="quiet" label={m.data_cancel()} disabled={busy} onclick={onclose} />
      <Button
        variant="danger"
        label={m.reset_confirm_action()}
        disabled={!ready}
        pending={busy}
        onclick={() => void confirmReset()}
      />
    </div>
  {/snippet}
</Sheet>

<style>
  .reset-body {
    display: grid;
    gap: 1rem;
  }
  .section {
    display: grid;
    gap: 0.35rem;
  }
  h3 {
    font-family: var(--font-heading);
    font-size: 1rem;
    font-weight: 700;
  }
  .lines {
    display: grid;
    gap: 0.35rem;
    margin: 0;
    padding-left: 1.2rem;
    font-size: 0.92rem;
  }
  .backup-row {
    display: flex;
    flex-wrap: wrap;
  }
  .confirm-field {
    display: grid;
    gap: 0.4rem;
    font-weight: 600;
  }
  input {
    min-height: var(--hit-target);
    padding: 0.5rem 0.75rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
    background: var(--bg-surface-raised);
    color: var(--text-primary);
    font: inherit;
  }
  .footer-actions {
    display: flex;
    flex-wrap: wrap;
    justify-content: flex-end;
    gap: 0.6rem;
    width: 100%;
  }
</style>
