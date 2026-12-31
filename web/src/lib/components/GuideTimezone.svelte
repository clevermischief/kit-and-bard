<script lang="ts">
  // Setup guide: the household timezone in one tap. Shown only when TZ does not set
  // the server's and the household has not chosen one.
  import { onMount } from "svelte";
  import { deviceTimezone, getTimezone, saveTimezone } from "../timezone";
  import { m } from "../paraglide/messages.js";
  import Button from "./Button.svelte";

  let server = $state("");
  let saved = $state(""),
    busy = $state(false),
    failed = $state(false);
  const device = deviceTimezone();

  onMount(() => {
    void getTimezone()
      .then((choice) => {
        server = choice.server;
        saved = choice.timezone;
      })
      .catch(() => {
        failed = true;
      });
  });

  async function choose(name: string) {
    busy = true;
    failed = false;
    try {
      saved = (await saveTimezone(name)).timezone;
    } catch {
      failed = true;
    } finally {
      busy = false;
    }
  }
</script>

<h3>{m.guide_timezone_title()}</h3>
<p class="hint">{m.guide_timezone_help()}</p>
{#if saved}<p class="ok" role="status">{m.guide_timezone_saved({ zone: saved })}</p>
{:else}
  <div class="actions">
    {#if device}<Button
        variant="primary"
        label={m.guide_timezone_use({ zone: device })}
        pending={busy}
        onclick={() => void choose(device)}
      />{/if}
    {#if server}<p class="hint">{m.guide_timezone_keep({ zone: server })}</p>{/if}
  </div>
{/if}
{#if failed}<p role="alert">{m.guide_timezone_failed()}</p>{/if}

<style>
  .actions {
    display: grid;
    gap: 0.5rem;
    justify-items: start;
  }
  .hint {
    color: var(--text-secondary);
    font-size: 0.875rem;
  }
  .ok {
    font-weight: 600;
    color: var(--status-ok);
  }
</style>
