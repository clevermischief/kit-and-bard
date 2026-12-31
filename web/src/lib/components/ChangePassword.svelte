<script lang="ts">
  import { m } from "../paraglide/messages.js";
  import { request } from "../api";
  import type { PasswordChange } from "../api/types.gen";

  let { ondone }: { ondone: () => void } = $props();
  let current = $state("");
  let replacement = $state("");
  let confirm = $state("");
  let busy = $state(false);
  let failed = $state(false);
  let mismatch = $derived(confirm !== "" && confirm !== replacement);
  let open = $state(false);

  function clearFields() {
    current = "";
    replacement = "";
    confirm = "";
  }

  async function submit(event: SubmitEvent) {
    event.preventDefault();
    if (busy || !current || !replacement || replacement !== confirm) return;
    busy = true;
    failed = false;
    try {
      await request("/api/v1/auth/password", { current, replacement } satisfies PasswordChange);
      ondone();
    } catch {
      failed = true;
    } finally {
      clearFields();
      busy = false;
    }
  }
</script>

<details
  bind:open
  ontoggle={() => {
    if (!open) {
      clearFields();
      failed = false;
    }
  }}
>
  <summary class="min-h-11 cursor-pointer py-3">{m.local_change_heading()}</summary>
  {#if open}
    <form class="grid max-w-lg gap-3" onsubmit={submit}>
      <p>{m.local_change_help()}</p>
      <label class="grid gap-1">
        {m.local_current_password()}
        <input
          type="password"
          autocomplete="current-password"
          bind:value={current}
          required
          maxlength="1024"
        />
      </label>
      <label class="grid gap-1">
        {m.local_new_password()}
        <input
          type="password"
          autocomplete="new-password"
          bind:value={replacement}
          required
          minlength="12"
          maxlength="1024"
        />
      </label>
      <label class="grid gap-1">
        {m.local_repeat_password()}
        <input
          type="password"
          autocomplete="new-password"
          bind:value={confirm}
          required
          minlength="12"
          maxlength="1024"
          aria-invalid={mismatch}
        />
      </label>
      {#if mismatch}<p role="status">{m.local_change_mismatch()}</p>{/if}
      {#if failed}<p role="alert">{m.local_change_failed()}</p>{/if}
      <button
        class="rounded border border-border bg-surface p-2 font-semibold"
        type="submit"
        disabled={busy || mismatch}
      >
        {busy ? m.local_working() : m.local_change_submit()}
      </button>
    </form>
  {/if}
</details>

<style>
  input {
    min-width: 0;
    min-height: var(--hit-target);
    padding: 0.5rem;
    color: var(--text-primary);
    background: var(--bg-surface);
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
  }
</style>
