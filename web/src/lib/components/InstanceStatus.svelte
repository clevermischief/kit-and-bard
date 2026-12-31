<script lang="ts">
  import { onMount } from "svelte";
  import { getSystemStatus } from "../api";
  import type { SystemStatus } from "../api/types.gen";
  import { m } from "../paraglide/messages.js";

  let { provider = true }: { provider?: boolean } = $props();

  let status = $state<SystemStatus | null>(null);
  let busy = $state(false);
  let failed = $state(false);

  async function refresh() {
    if (busy) return;
    busy = true;
    failed = false;
    try {
      status = await getSystemStatus();
    } catch {
      status = null;
      failed = true;
    } finally {
      busy = false;
    }
  }

  function accountLabel(value: string): string {
    switch (value) {
      case "ok":
        return m.status_account_connected();
      case "refreshing":
        return m.status_account_refreshing();
      case "not_linked":
        return m.status_account_unlinked();
      case "needs_sign_in":
        return m.status_account_sign_in();
      default:
        return m.status_check_unavailable();
    }
  }

  onMount(() => {
    void refresh();
  });
</script>

<section aria-labelledby="instance-heading" class="grid gap-3 rounded border border-border p-3">
  <div class="flex flex-wrap items-center justify-between gap-2">
    <h3 id="instance-heading" class="font-heading font-semibold">{m.status_heading()}</h3>
    <button class="rounded border border-border px-3 py-2" onclick={refresh} disabled={busy}>
      {busy ? m.status_checking() : m.status_refresh()}
    </button>
  </div>
  {#if failed}<p role="alert">{m.status_load_failed()}</p>{/if}
  {#if status}
    <p role="status" class="font-semibold">
      {status.ready ? m.status_ready() : m.status_not_ready()}
    </p>
    <dl class="grid gap-2 text-sm">
      <div class="flex flex-wrap justify-between gap-2">
        <dt>{m.status_storage()}</dt>
        <dd>{status.storage === "ok" ? m.status_available() : m.status_check_unavailable()}</dd>
      </div>
      <div class="flex flex-wrap justify-between gap-2">
        <dt>{m.status_web()}</dt>
        <dd>{status.web === "ok" ? m.status_available() : m.status_check_unavailable()}</dd>
      </div>
      <div class="flex flex-wrap justify-between gap-2">
        <dt>{m.access_mode_label()}</dt>
        <dd>
          {status.authentication === "none"
            ? m.access_none_label()
            : status.authentication === "admin"
              ? m.access_admin_label()
              : m.status_check_unavailable()}
        </dd>
      </div>
      {#if provider}<div class="flex flex-wrap justify-between gap-2">
          <dt>{m.status_account()}</dt>
          <dd>{accountLabel(status.account)}</dd>
        </div>{/if}
      {#if status.studio_account !== "not_required"}<div
          class="flex flex-wrap justify-between gap-2"
        >
          <dt>{m.status_studio_account()}</dt>
          <dd>{accountLabel(status.studio_account)}</dd>
        </div>{/if}
    </dl>
    {#if status.needs_admin}<p>{m.status_admin_setup()}</p>{/if}
    <p class="text-sm text-muted">{m.status_local_only()}</p>
  {/if}
</section>
