<script lang="ts">
  import { m } from "../paraglide/messages.js";
  import { request } from "../api";
  import type { Attempt } from "../api/types.gen";

  let { claim, ondone }: { claim: boolean; ondone: () => Promise<void> } = $props();
  let name = $state("");
  let password = $state("");
  let code = $state("");
  let busy = $state(false);
  let failed = $state(false);

  async function submit(event: SubmitEvent) {
    event.preventDefault();
    if (busy) return;
    busy = true;
    failed = false;
    try {
      await request(`/api/v1/auth/${claim ? "claim" : "login"}`, {
        name,
        password,
        setup_code: code,
      } satisfies Attempt);
      password = "";
      code = "";
      await ondone();
    } catch {
      password = "";
      failed = true;
    } finally {
      busy = false;
    }
  }
</script>

<form onsubmit={submit} class="grid max-w-lg gap-3">
  <h3 class="font-heading text-lg font-semibold">
    {claim ? m.local_claim_heading() : m.local_login_heading()}
  </h3>
  <label class="grid gap-1">
    {m.local_name()}
    <input
      class="rounded border border-border bg-surface p-2 text-primary"
      bind:value={name}
      autocomplete="username"
      required
      maxlength="80"
    />
  </label>
  <label class="grid gap-1">
    {m.local_password()}
    <input
      class="rounded border border-border bg-surface p-2 text-primary"
      type="password"
      bind:value={password}
      autocomplete={claim ? "new-password" : "current-password"}
      required
      minlength="12"
      maxlength="1024"
    />
  </label>
  {#if claim}
    <label class="grid gap-1">
      {m.local_setup_code()}
      <input
        class="rounded border border-border bg-surface p-2 text-primary"
        bind:value={code}
        autocomplete="off"
        required
      />
    </label>
  {/if}
  {#if failed}<p role="alert">{m.setup_error()}</p>{/if}
  <button
    class="rounded border border-border bg-surface p-2 font-semibold"
    type="submit"
    disabled={busy}
  >
    {busy ? m.local_working() : claim ? m.local_claim() : m.local_login()}
  </button>
</form>
