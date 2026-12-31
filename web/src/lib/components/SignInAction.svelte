<script lang="ts">
  import { m } from "../paraglide/messages.js";
  import { request, authorizationURL } from "../api";
  import type { CallbackRequest, ConnectRequest } from "../api/types.gen";
  import Button from "./Button.svelte";
  import Notice from "./Notice.svelte";

  // Players and Studio sign in with separate apps and hold separate grants. The app's
  // client ID and callback address are set in the server's environment, not here.
  let {
    app,
    configured,
    paste = false,
    relay = false,
    status,
    ondone,
  }: {
    app: "players" | "studio";
    configured: boolean;
    paste?: boolean;
    relay?: boolean;
    status: string;
    ondone: () => void | Promise<void>;
  } = $props();

  let busy = $state(false);
  let failed = $state(false);
  let copiedOrigin = $state(false);
  let authURL = $state("");
  let pasted = $state("");
  const serverOrigin = typeof window !== "undefined" ? window.location.origin : "";

  async function copyOrigin() {
    if (!serverOrigin) return;
    try {
      await navigator.clipboard.writeText(serverOrigin);
      copiedOrigin = true;
      window.setTimeout(() => {
        copiedOrigin = false;
      }, 2500);
    } catch {
      copiedOrigin = false;
    }
  }

  // Reserve the tab during the click, before the asynchronous PKCE request. Remove access to
  // this window while it is still blank. A blocked tab leaves the manual link available.
  function openTab(): Window | null {
    let tab: Window | null = null;
    try {
      tab = window.open("about:blank", "_blank");
      if (tab) tab.opener = null;
      return tab;
    } catch {
      tab?.close();
      return null;
    }
  }

  let blocked = $state(false);
  async function connect() {
    if (busy) return;
    pasted = "";
    blocked = false;
    const tab = openTab();
    busy = true;
    failed = false;
    authURL = "";
    try {
      const response = await request("/api/v1/yoto/connect", { app } satisfies ConnectRequest);
      authURL = authorizationURL(response);
      if (tab && !tab.closed) tab.location.replace(authURL);
      else blocked = true;
    } catch {
      tab?.close();
      failed = true;
    } finally {
      busy = false;
    }
  }

  async function finish(event: SubmitEvent) {
    event.preventDefault();
    if (busy) return;
    busy = true;
    failed = false;
    try {
      await request("/api/v1/yoto/complete", { callback: pasted } satisfies CallbackRequest);
      pasted = "";
      authURL = "";
      await ondone();
    } catch {
      failed = true;
    } finally {
      busy = false;
    }
  }
</script>

<div class="grid min-w-0 gap-3">
  {#if !configured}<p class="text-muted">{m.yoto_missing_client()}</p>{/if}
  <Button
    variant={status === "ok" ? "secondary" : "primary"}
    label={status === "needs_sign_in" ? m.yoto_reconnect() : m.yoto_connect()}
    pending={busy}
    disabled={!configured}
    onclick={() => void connect()}
  />
  {#if relay && status !== "ok" && serverOrigin}
    <div class="relay-tip">
      <p class="text-muted">{m.yoto_relay_tip({ origin: serverOrigin })}</p>
      <Button
        type="button"
        variant="quiet"
        label={copiedOrigin ? m.oauth_copied() : m.yoto_relay_copy()}
        onclick={() => void copyOrigin()}
      />
    </div>
  {/if}
  {#if authURL}
    {#if blocked}<a
        class="inline-flex min-h-11 w-fit items-center font-semibold underline"
        href={authURL}
        target="_blank"
        rel="noopener noreferrer"
      >
        {m.yoto_redirecting()}
      </a>{/if}
    {#if paste}
      <p class="text-muted">{m.yoto_paste_help()}</p>
      <form onsubmit={finish} class="grid gap-2">
        <label class="grid gap-1">
          {m.yoto_paste_label()}
          <input
            class="min-w-0 w-full min-h-11 rounded border border-border bg-surface p-2 text-primary"
            bind:value={pasted}
            type="url"
            autocomplete="off"
            required
          />
        </label>
        <Button type="submit" variant="primary" label={m.yoto_paste_submit()} pending={busy} />
      </form>
    {/if}
  {/if}
  {#if failed}<Notice tone="error">{m.setup_error()}</Notice>{/if}
</div>

<style>
  .grid :global(.kb-button) {
    justify-self: start;
  }
  .relay-tip {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.4rem 0.65rem;
    font-size: 0.875rem;
  }
</style>
