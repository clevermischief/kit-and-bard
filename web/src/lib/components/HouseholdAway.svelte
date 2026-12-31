<script lang="ts">
  import { onMount } from "svelte";
  // How the household reaches Kit & Bard away from home. It only changes what the
  // "Can't reach Kit & Bard" notice suggests: the home network, or the home network or VPN.
  import { getDiagnostics, saveAway } from "../diagnostics";
  import { m } from "../paraglide/messages.js";
  import Button from "./Button.svelte";

  let { expanded = false }: { expanded?: boolean } = $props();
  let open = $state(false);
  onMount(() => {
    if (expanded) open = true;
  });
  let current = $state("");
  let chosen = $state("home");
  let busy = $state(false),
    failed = $state(false),
    saved = $state(false);

  async function load() {
    busy = true;
    failed = false;
    try {
      current = chosen = (await getDiagnostics()).config.away;
    } catch {
      failed = true;
    } finally {
      busy = false;
    }
  }

  async function save(event: SubmitEvent) {
    event.preventDefault();
    if (busy) return;
    busy = true;
    failed = false;
    saved = false;
    try {
      current = chosen = (await saveAway(chosen)).config.away;
      saved = true;
    } catch {
      failed = true;
    } finally {
      busy = false;
    }
  }
</script>

<details
  bind:open
  ontoggle={(event) => {
    if (event.currentTarget.open && !current && !busy) void load();
  }}
  class="rounded-xl border border-border bg-surface px-4"
>
  <summary class="min-h-11 cursor-pointer py-3 text-sm font-semibold">{m.away_heading()}</summary>
  {#if open}
    <form
      class="away"
      onsubmit={save}
      oninput={() => {
        saved = false;
      }}
    >
      <p class="hint">{m.away_help()}</p>
      {#if current}
        <fieldset>
          <legend class="sr-only">{m.away_heading()}</legend>
          <label>
            <input type="radio" name="away" value="home" bind:group={chosen} />
            {m.away_home()}
          </label>
          <label>
            <input type="radio" name="away" value="vpn" bind:group={chosen} />
            {m.away_vpn()}
          </label>
        </fieldset>
        <div class="actions">
          <Button
            type="submit"
            label={m.away_save()}
            pending={busy}
            disabled={chosen === current}
          />
          {#if saved}<span role="status">{m.away_saved()}</span>{/if}
        </div>
      {:else if busy}<p role="status">{m.away_loading()}</p>{/if}
      {#if failed}<p role="alert">{m.away_failed()}</p>{/if}
    </form>
  {/if}
</details>

<style>
  .away {
    display: grid;
    gap: 0.75rem;
    margin-bottom: 1rem;
  }
  fieldset {
    display: grid;
    gap: 0.25rem;
    border: 0;
    margin: 0;
    padding: 0;
  }
  label {
    display: flex;
    align-items: center;
    gap: 0.6rem;
    min-height: var(--hit-target);
    font-size: 0.95rem;
  }
  input {
    width: 1.15rem;
    height: 1.15rem;
    accent-color: var(--accent-kit);
  }
  .hint {
    color: var(--text-secondary);
    font-size: 0.875rem;
  }
  .actions {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.75rem;
  }
</style>
