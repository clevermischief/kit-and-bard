<script lang="ts">
  import { untrack } from "svelte";
  import type { Config } from "../api/types.gen";
  import { saveDiagnostics } from "../diagnostics";
  import { m } from "../paraglide/messages.js";

  let { config, busy, onsaved }: { config: Config; busy: boolean; onsaved: () => void } = $props();
  const initial = untrack(() => config);
  let enabled = $state(initial.enabled);
  let interval = $state(initial.interval_minutes);
  let resolvers = $state(initial.resolvers.join(", "));
  let notices = $state(initial.notices);
  let start = $state(initial.quiet_start);
  let end = $state(initial.quiet_end);
  let saving = $state(false);
  let failed = $state(false);
  let saved = $state(false);

  async function save(event: SubmitEvent) {
    event.preventDefault();
    if (busy || saving) return;
    saving = true;
    failed = false;
    saved = false;
    try {
      // The away wording is set in Household settings; keep whatever it is now.
      await saveDiagnostics({
        enabled,
        interval_minutes: interval,
        resolvers: resolvers.split(",").map((v) => v.trim()),
        notices,
        quiet_start: start,
        quiet_end: end,
        away: config.away,
      });
      saved = true;
      onsaved();
    } catch {
      failed = true;
    } finally {
      saving = false;
    }
  }
</script>

<details class="rounded border border-border p-3">
  <summary class="font-semibold">{m.diag_settings()}</summary>
  <form onsubmit={save} class="grid gap-3 pt-3">
    <label><input type="checkbox" bind:checked={enabled} /> {m.diag_automatic()}</label>
    <label>
      {m.diag_interval()} <input type="number" min="5" max="1440" required bind:value={interval} />
    </label>
    <label>
      {m.diag_resolvers()} <input class="w-full" required maxlength="200" bind:value={resolvers} />
    </label>
    <p class="text-sm text-muted">{m.diag_resolver_help()}</p>
    <label><input type="checkbox" bind:checked={notices} /> {m.diag_notices()}</label>
    <p class="text-sm text-muted">{m.diag_notice_help()}</p>
    <label>
      {m.diag_quiet_start()} <input type="number" min="0" max="23" required bind:value={start} />
    </label>
    <label>
      {m.diag_quiet_end()} <input type="number" min="0" max="23" required bind:value={end} />
    </label>
    <p class="text-sm text-muted">{m.diag_quiet_help()}</p>
    <button
      class="rounded border border-border px-3 py-2 justify-self-start"
      disabled={busy || saving}
    >
      {m.diag_save()}
    </button>
    {#if failed}<p role="alert">{m.diag_save_failed()}</p>{/if}
    {#if saved}<p role="status">{m.diag_saved()}</p>{/if}
  </form>
</details>

<style>
  input {
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-sm);
    padding: 0.4rem;
    background: var(--bg-surface);
    color: var(--text-primary);
  }
  input[type="number"] {
    width: 6rem;
  }
</style>
